"""Per-application transport. The OS redirector supplies the original destination."""
import argparse
import asyncio
import contextlib
import ipaddress
import json
import os
import socket
import sys
import threading
from urllib.parse import urlsplit

from mitmproxy_rs import local


def emit(kind, message="", **fields):
    print(json.dumps(dict(kind=kind, message=message, **fields)), flush=True)


def proxy_address(value):
    value = value.strip()
    url = urlsplit(value if "://" in value else "socks5://" + value)
    if (url.scheme not in ("http", "socks5") or not url.hostname or not url.port
            or url.username is not None or url.path not in ("", "/") or url.query or url.fragment):
        raise ValueError("请输入本地 HTTP 或 SOCKS5 代理地址")
    if not ipaddress.ip_address(url.hostname).is_loopback:
        raise ValueError("上游代理须使用本机回环地址")
    return url.scheme, (url.hostname, url.port)


def encode_address(host, port):
    try:
        ip = ipaddress.ip_address(host)
        data = bytes([1 if ip.version == 4 else 4]) + ip.packed
    except ValueError:
        domain = host.encode("idna")
        data = bytes([3, len(domain)]) + domain
    return data + port.to_bytes(2, "big")


async def socks(proxy, target, command=1):
    reader, writer = await asyncio.open_connection(*proxy)
    try:
        writer.write(b"\x05\x01\x00")
        if await reader.readexactly(2) != b"\x05\x00":
            raise OSError("上游不接受 SOCKS5 无密码连接")
        writer.write(bytes([5, command, 0]) + encode_address(*target))
        version, code, reserved, family = await reader.readexactly(4)
        if (version, code, reserved) != (5, 0, 0):
            raise OSError(f"SOCKS5 请求失败（返回码 {code}）")
        if family == 3:
            length = (await reader.readexactly(1))[0]
            host = (await reader.readexactly(length)).decode("ascii")
        elif family in (1, 4):
            size = 4 if family == 1 else 16
            host = str(ipaddress.ip_address(await reader.readexactly(size)))
        else:
            raise OSError("上游返回未知地址类型")
        port = int.from_bytes(await reader.readexactly(2), "big")
        return reader, writer, (host, port)
    except BaseException:
        writer.close()
        raise


def destination(stream):
    # Windows supplies the destination in sockname. The native API raises
    # KeyError for an absent optional field unless given an explicit fallback.
    return stream.get_extra_info("remote_endpoint", stream.get_extra_info("sockname"))


async def http_connect(proxy, target):
    host, port = target
    host = host.encode("idna").decode("ascii")
    if not host or any(ord(ch) <= 32 or ord(ch) >= 127 or ch in "/?#@[]" for ch in host):
        raise ValueError("HTTP CONNECT 目标地址无效")
    if ":" in host:
        host = f"[{ipaddress.IPv6Address(host)}]"
    authority = f"{host}:{port}"
    reader, writer = await asyncio.open_connection(*proxy)
    try:
        writer.write(f"CONNECT {authority} HTTP/1.1\r\nHost: {authority}\r\n\r\n".encode("ascii"))
        await writer.drain()
        while True:
            headers = await reader.readuntil(b"\r\n\r\n")
            status = headers.split(b"\r\n", 1)[0].split()
            if len(status) < 2 or status[0] not in (b"HTTP/1.0", b"HTTP/1.1") or not status[1].isdigit():
                raise OSError("上游未返回有效的 HTTP CONNECT 响应，请检查代理端口")
            code = int(status[1])
            if 200 <= code < 300:
                return reader, writer
            if not 100 <= code < 200 or code == 101:
                raise OSError(f"HTTP 代理拒绝 CONNECT（状态码 {code}）")
    except BaseException:
        writer.close()
        raise


def loopback(host):
    if host.lower().rstrip(".") == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False


class Relay:
    def __init__(self, proxy, protocol="socks5"):
        self.proxy = proxy
        self.protocol = protocol
        self.active = self.total = self.up = self.down = 0
        self.last = ""

    async def connect(self, target):
        if self.protocol == "http":
            return await http_connect(self.proxy, target)
        reader, writer, _ = await socks(self.proxy, target)
        return reader, writer

    async def pump(self, reader, writer, upload):
        while data := await reader.read(65536):
            writer.write(data)
            await writer.drain()
            if upload:
                self.up += len(data)
            else:
                self.down += len(data)
        writer.write_eof()

    async def tcp(self, stream):
        writer = None
        try:
            target = destination(stream)
            async with asyncio.timeout(15):
                if loopback(target[0]):
                    reader, writer = await asyncio.open_connection(*target)
                else:
                    reader, writer = await self.connect(target)
            self.active += 1
            self.total += 1
            route = "本地回环" if loopback(target[0]) else self.protocol.upper()
            self.last = f"TCP   {target[0]}:{target[1]}   {route}"
            async with asyncio.TaskGroup() as tasks:
                tasks.create_task(self.pump(stream, writer, True))
                tasks.create_task(self.pump(reader, stream, False))
        except Exception as exc:
            self.last = f"TCP   {destination(stream)}   {exc}"
        finally:
            if writer is not None:
                self.active -= 1
                writer.close()
            stream.close()

    async def udp(self, stream):
        writer = sock = None
        tasks = []
        counted = False
        try:
            target = destination(stream)
            local_flow = loopback(target[0])
            if not local_flow and self.protocol == "http":
                self.last = "UDP 连接已关闭 · HTTP CONNECT 仅转发 TCP"
                return
            endpoint = target
            header = b""
            loop = asyncio.get_running_loop()
            async with asyncio.timeout(15):
                if not local_flow:
                    control, writer, endpoint = await socks(self.proxy, ("0.0.0.0", 0), 3)
                    if endpoint[0] in ("0.0.0.0", "::"):
                        endpoint = self.proxy[0], endpoint[1]
                    header = b"\0\0\0" + encode_address(*target)
                family, _, _, _, addr = (await loop.getaddrinfo(*endpoint, type=socket.SOCK_DGRAM))[0]
                sock = socket.socket(family, socket.SOCK_DGRAM)
                sock.setblocking(False)
                await loop.sock_connect(sock, addr)

            async def upload():
                while data := await asyncio.wait_for(stream.read(65535), 120):
                    await loop.sock_sendall(sock, header + data)
                    self.up += len(data)

            async def download():
                while True:
                    data = await loop.sock_recv(sock, 65535)
                    if header:
                        if len(data) < 5 or data[:3] != b"\0\0\0":
                            continue
                        offset = {1: 10, 4: 22, 3: 7 + data[4]}.get(data[3])
                        if offset is None or len(data) < offset:
                            continue
                        data = data[offset:]
                    stream.write(data)
                    await stream.drain()
                    self.down += len(data)

            self.total += 1
            self.active += 1
            counted = True
            self.last = f"UDP   {target[0]}:{target[1]}" + ("   本地回环" if local_flow else "   SOCKS5")
            tasks = [asyncio.create_task(upload()), asyncio.create_task(download())]
            if writer:
                tasks.append(asyncio.create_task(control.read(1)))
            done, _ = await asyncio.wait(tasks, return_when=asyncio.FIRST_COMPLETED)
            for task in done:
                task.result()
        except TimeoutError:
            pass
        except Exception as exc:
            self.last = f"UDP   {destination(stream)}   {exc}"
        finally:
            for task in tasks:
                task.cancel()
            await asyncio.gather(*tasks, return_exceptions=True)
            if counted:
                self.active -= 1
            if sock:
                sock.close()
            if writer:
                writer.close()
            stream.close()

    async def report(self):
        last = None
        while True:
            current = (self.active, self.total, self.up, self.down, self.last)
            if current != last:
                emit("traffic", self.last, active=self.active, total=self.total, up=self.up, down=self.down)
                last = current
            await asyncio.sleep(0.5)


async def run(args):
    protocol, proxy = proxy_address(args.proxy)
    relay = Relay(proxy, protocol)
    if args.action == "check":
        import ssl
        async with asyncio.timeout(15):
            reader, writer = await relay.connect(("huggingface.co", 443))
            try:
                await writer.start_tls(ssl.create_default_context(), server_hostname="huggingface.co")
                writer.write(b"HEAD / HTTP/1.1\r\nHost: huggingface.co\r\nConnection: close\r\n\r\n")
                await writer.drain()
                line = (await reader.readline()).decode("ascii", "replace").strip()
                if not line.startswith("HTTP/"):
                    raise OSError("未收到 Hugging Face 的 HTTP 响应")
                emit("check", f"Hugging Face · {line}")
            finally:
                writer.close()
        return

    name = args.process.strip()
    if not name or any(c in name for c in ",!\r\n") or name == "0":
        raise ValueError("请输入单个进程名或正整数 PID")
    if any(name.casefold() in item for item in ("mihomo.exe", "clash party.exe", "flowport.exe",
            "flowport-engine.exe", "windows-redirector.exe", "mitmproxy redirector")) or name == str(os.getpid()):
        raise ValueError("请选择使用代理的应用，避免匹配代理工具自身")
    # Verify the local listener independently of any external destination.
    async with asyncio.timeout(10):
        reader, writer = await asyncio.open_connection(*proxy)
        try:
            if protocol == "socks5":
                writer.write(b"\x05\x01\x00")
                if await reader.readexactly(2) != b"\x05\x00":
                    raise OSError("本地端口未接受 SOCKS5 握手")
        finally:
            writer.close()
    server = await local.start_local_redirector(relay.tcp, relay.udp)
    server.set_intercept(name + ",!" + str(os.getpid()))
    emit("ready", name)
    loop = asyncio.get_running_loop()
    stop = asyncio.Event()

    def parent_pipe():
        with contextlib.suppress(OSError):
            os.read(0, 1)  # A stop command or EOF when the parent exits.
        with contextlib.suppress(RuntimeError):
            loop.call_soon_threadsafe(stop.set)

    threading.Thread(target=parent_pipe, daemon=True).start()
    report = asyncio.create_task(relay.report())
    stopped = asyncio.create_task(stop.wait())
    closed = asyncio.ensure_future(server.wait_closed())
    try:
        done, _ = await asyncio.wait([closed, stopped], return_when=asyncio.FIRST_COMPLETED)
        if closed in done and not stop.is_set():
            raise OSError("系统重定向服务已退出，请检查系统授权及驱动状态")
    finally:
        report.cancel()
        stopped.cancel()
        server.close()
        await closed


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["check", "run"])
    parser.add_argument("--proxy", default="127.0.0.1:7890")
    parser.add_argument("--process", default="LM Studio")
    try:
        asyncio.run(run(parser.parse_args()))
    except Exception as error:
        emit("error", str(error) or type(error).__name__)
        sys.exit(1)
