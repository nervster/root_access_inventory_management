// Serves the built web app and forwards /api to this run's API, like nginx does in production.
// Usage: node serve.mjs <dist dir> <web port> <api port>
import { createReadStream, existsSync, statSync } from 'node:fs'
import http from 'node:http'
import path from 'node:path'

const [dist, webPort, apiPort] = process.argv.slice(2)
if (!dist || !webPort || !apiPort) {
  console.error('usage: node serve.mjs <dist dir> <web port> <api port>')
  process.exit(2)
}

const types = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml',
  '.png': 'image/png', '.ico': 'image/x-icon', '.json': 'application/json', '.woff2': 'font/woff2', '.webmanifest': 'application/manifest+json',
}

http
  .createServer((req, res) => {
    if (req.url.startsWith('/api/') || req.url === '/api') {
      const upstream = http.request(
        { host: '127.0.0.1', port: apiPort, path: req.url, method: req.method, headers: req.headers },
        (up) => {
          res.writeHead(up.statusCode, up.headers)
          up.pipe(res)
        },
      )
      upstream.on('error', (err) => {
        res.writeHead(502, { 'content-type': 'application/json' })
        res.end(JSON.stringify({ error: `api unreachable: ${err.message}` }))
      })
      req.pipe(upstream)
      return
    }
    const urlPath = decodeURIComponent(new URL(req.url, 'http://x').pathname)
    let file = path.join(dist, path.normalize(urlPath))
    if (!file.startsWith(path.resolve(dist)) || !existsSync(file) || statSync(file).isDirectory()) {
      file = path.join(dist, 'index.html') // client-side routes
    }
    res.writeHead(200, { 'content-type': types[path.extname(file)] ?? 'application/octet-stream' })
    createReadStream(file).pipe(res)
  })
  .listen(Number(webPort), '127.0.0.1', () => console.log(`web listening on http://localhost:${webPort}`))
