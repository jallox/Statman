import http from "node:http";

const port = Number(process.env.FIXTURE_PORT ?? 8099);
const host = process.env.FIXTURE_HOST ?? "127.0.0.1";

const server = http.createServer((request, response) => {
  if (request.url === "/health" || request.url === "/") {
    response.writeHead(200, { "Content-Type": "application/json" });
    response.end(JSON.stringify({ status: "ok", service: "statman-e2e-fixture" }));
    return;
  }
  if (request.url === "/slow") {
    setTimeout(() => {
      response.writeHead(200, { "Content-Type": "application/json" });
      response.end(JSON.stringify({ status: "ok", slow: true }));
    }, Number(process.env.FIXTURE_SLOW_MS ?? 500));
    return;
  }
  response.writeHead(404, { "Content-Type": "application/json" });
  response.end(JSON.stringify({ error: "not found" }));
});

server.listen(port, host, () => {
  process.stdout.write(`Statman e2e fixture listening on http://${host}:${port}/health\n`);
});

const shutdown = () => server.close(() => process.exit(0));
process.on("SIGINT", shutdown);
process.on("SIGTERM", shutdown);
