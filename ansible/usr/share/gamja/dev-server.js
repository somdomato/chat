import * as http from "http";
import * as tls from "tls";
import * as fs from "fs";
import * as path from "path";
import split from "split";
import { WebSocketServer } from "ws";

const WS_BAD_GATEWAY = 1014;

const usage = `usage: [options...] [host]

Starts an HTTP server delivering static files. If [host] is specified, the
server will proxy WebSocket connections to the specified remote IRC server.

Options:
  -p <port>  Listening port (default: 8080)
  -h         Show help message
`;

let localPort = 8080;
let remoteHost;
let remotePort = 6697;

let args = process.argv.slice(2);
while (args.length > 0 && args[0].startsWith("-")) {
	switch (args[0]) {
	case "-p":
		localPort = parseInt(args[1], 10);
		args = args.slice(2);
		break;
	default:
		console.log(usage);
		process.exit(args[0] === "-h" ? 0 : 1);
	}
}
remoteHost = args[0];

const MIME_TYPES = {
	".css": "text/css",
	".html": "text/html",
	".ico": "image/x-icon",
	".js": "text/javascript",
	".json": "application/json",
	".mjs": "text/javascript",
	".svg": "image/svg+xml",
};

// Substitui o node-static, abandonado e com falha de leitura fora da pasta
// (GHSA-5g97-whc9-8g7j): só serve arquivos cujo caminho real está em rootDir.
const rootDir = fs.realpathSync(".");

function resolveFile(url) {
	try {
		let pathname = decodeURIComponent(new URL(url, "http://localhost").pathname);
		let file = fs.realpathSync(path.join(rootDir, pathname));
		if (fs.statSync(file).isDirectory()) {
			file = fs.realpathSync(path.join(file, "index.html"));
		}
		return file.startsWith(rootDir + path.sep) ? file : null;
	} catch {
		return null;
	}
}

let server = http.createServer((req, res) => {
	let file = resolveFile(req.url);
	if (!file) {
		res.writeHead(404);
		res.end("Not found");
		return;
	}
	let type = MIME_TYPES[path.extname(file)] || "application/octet-stream";
	res.writeHead(200, { "Content-Type": type });
	fs.createReadStream(file).on("error", () => res.destroy()).pipe(res);
});

if (remoteHost) {
	let wsServer = new WebSocketServer({ server });
	wsServer.on("connection", (ws) => {
		let client = tls.connect(remotePort, remoteHost, {
			ALPNProtocols: ["irc"],
		});

		ws.on("message", (data) => {
			client.write(data.toString() + "\r\n");
		});

		ws.on("close", () => {
			client.destroy();
		});

		client.pipe(split()).on("data", (data) => {
			ws.send(data.toString());
		});

		client.on("end", () => {
			ws.close();
		});

		client.on("error", (err) => {
			console.log(err);
			ws.close(WS_BAD_GATEWAY);
		});
	});
}

server.listen(localPort, "localhost");

let msg = "HTTP server listening on http://localhost:" + localPort;
if (remoteHost) {
	msg += " and proxying WebSockets to " + remoteHost;
}
console.log(msg);
