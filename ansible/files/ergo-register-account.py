#!/usr/bin/env python3
"""Garante que uma conta exista no Ergo (registra se ainda não existir).

Usado pelo playbook para registrar o nick da ponte do Telegram (Matterbridge)
sem precisar de oper/SAREGISTER. Conecta no listener plaintext de loopback do
Ergo e trabalha ANTES de completar o registro da conexão (nunca manda USER, então
a conexão não entra na rede nem aparece para ninguém):

  1. tenta SASL PLAIN com conta+senha → sucesso = conta já existe com essa
     senha, nada a fazer;
  2. se o SASL falhar, manda NICK <conta> (sem USER) e usa a extensão
     draft/account-registration (`REGISTER * * <senha>`, habilitada por
     accounts.registration.allow-before-connect no ircd.yaml). O Ergo exige
     conta == nick, e responde o mesmo USERNAME_EXISTS tanto para "conta já
     existe" quanto para "nick em uso por alguém conectado" — por isso os dois
     casos viram UNAVAILABLE e quem chama decide (o playbook para a ponte,
     que pode estar segurando o nick sem conta, e tenta de novo).

Senha vem de ERGO_ACCOUNT_PASSWORD (env), nunca da linha de comando, para não
aparecer em `ps`. Saída: uma linha com o status, para o Ansible decidir
changed/failed:

  EXISTS                   conta já existia, senha confere   (exit 0)
  REGISTERED               conta criada agora                 (exit 0)
  UNAVAILABLE              conta existe com outra senha, ou o nick está
                           em uso por alguém conectado          (exit 3)
  ERROR <detalhe>          qualquer outra falha               (exit 1)

Só biblioteca padrão — roda com o python3 que o Ansible já exige no host.
"""

import base64
import os
import socket
import sys

HOST = "127.0.0.1"
PORT = 6667
TIMEOUT = 15


def parse(line):
    """Devolve (comando, params) de uma linha IRC (ignora tags/prefixo)."""
    if line.startswith("@"):
        line = line.split(" ", 1)[1] if " " in line else ""
    if line.startswith(":"):
        line = line.split(" ", 1)[1] if " " in line else ""
    trailing = None
    if " :" in line:
        line, trailing = line.split(" :", 1)
    params = line.split()
    if trailing is not None:
        params.append(trailing)
    if not params:
        return "", []
    return params[0].upper(), params[1:]


class Conn:
    def __init__(self, host, port):
        self.sock = socket.create_connection((host, port), timeout=TIMEOUT)
        self.buf = b""

    def send(self, line):
        self.sock.sendall(line.encode("utf-8") + b"\r\n")

    def lines(self):
        while True:
            while b"\n" in self.buf:
                raw, self.buf = self.buf.split(b"\n", 1)
                yield raw.decode("utf-8", "replace").rstrip("\r")
            chunk = self.sock.recv(4096)
            if not chunk:
                raise ConnectionError("conexão encerrada pelo servidor")
            self.buf += chunk


def ensure_account(account, password, host=HOST, port=PORT):
    c = Conn(host, port)
    lines = c.lines()
    try:
        c.send("CAP LS 302")
        caps = set()
        for line in lines:
            cmd, p = parse(line)
            if cmd == "CAP" and len(p) >= 3 and p[1] == "LS":
                caps.update(tok.split("=", 1)[0] for tok in p[-1].split())
                if p[2] != "*":  # última linha do LS multi-linha
                    break
        want = [cap for cap in ("sasl", "draft/account-registration") if cap in caps]
        if "draft/account-registration" not in want:
            return "ERROR servidor não anuncia draft/account-registration"

        c.send("CAP REQ :" + " ".join(want))
        for line in lines:
            cmd, p = parse(line)
            if cmd == "CAP" and len(p) >= 2 and p[1] in ("ACK", "NAK"):
                if p[1] == "NAK":
                    return "ERROR CAP NAK: " + p[-1]
                break

        # 1) A conta já existe com esta senha?
        if "sasl" in want:
            c.send("AUTHENTICATE PLAIN")
            for line in lines:
                cmd, p = parse(line)
                if cmd == "AUTHENTICATE" and p and p[0] == "+":
                    blob = "\0".join((account, account, password)).encode("utf-8")
                    c.send("AUTHENTICATE " + base64.b64encode(blob).decode("ascii"))
                elif cmd == "903":  # RPL_SASLSUCCESS
                    return "EXISTS"
                elif cmd in ("902", "904", "905", "906", "907"):
                    break  # falhou: conta inexistente ou senha errada

        # 2) Tentar registrar. O Ergo exige que a conta seja o nick da
        #    conexão: manda só NICK (sem USER, a conexão nunca completa o
        #    registro nem aparece para ninguém). Se o nick estiver em uso
        #    (ex.: a própria ponte conectada sem conta), devolve UNAVAILABLE
        #    para o playbook parar o serviço e tentar de novo.
        c.send("NICK " + account)
        c.send("REGISTER * * :" + password)
        for line in lines:
            cmd, p = parse(line)
            if cmd == "433":  # ERR_NICKNAMEINUSE
                return "UNAVAILABLE"
            if cmd == "432":  # ERR_ERRONEUSNICKNAME
                return "ERROR nick inválido: " + " ".join(p[1:])
            if cmd == "REGISTER" and p and p[0] == "SUCCESS":
                return "REGISTERED"
            if cmd == "REGISTER" and p and p[0] == "VERIFICATION_REQUIRED":
                return "ERROR registro exige verificação por e-mail"
            if cmd == "FAIL" and len(p) >= 2 and p[0] == "REGISTER":
                if p[1] in ("ACCOUNT_EXISTS", "USERNAME_EXISTS"):
                    return "UNAVAILABLE"
                return "ERROR " + " ".join(p[1:])
            if cmd == "ERROR":
                return "ERROR " + " ".join(p)
        return "ERROR resposta inesperada"
    finally:
        try:
            c.send("QUIT")
        except OSError:
            pass
        c.sock.close()


def main():
    if len(sys.argv) != 2:
        print("ERROR uso: ergo-register-account.py <conta>  (senha em ERGO_ACCOUNT_PASSWORD)")
        return 1
    password = os.environ.get("ERGO_ACCOUNT_PASSWORD", "")
    if not password.strip():
        print("ERROR ERGO_ACCOUNT_PASSWORD vazio")
        return 1
    try:
        status = ensure_account(sys.argv[1], password)
    except (OSError, ConnectionError) as e:
        status = "ERROR " + str(e)
    print(status)
    if status in ("EXISTS", "REGISTERED"):
        return 0
    return 3 if status == "UNAVAILABLE" else 1


if __name__ == "__main__":
    sys.exit(main())
