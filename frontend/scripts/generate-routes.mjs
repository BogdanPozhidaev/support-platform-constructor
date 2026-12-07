import fs from 'node:fs/promises'
const contract = JSON.parse(
  await fs.readFile(new URL('../../api/openapi.json', import.meta.url), 'utf8'),
)
const operations = Object.fromEntries(
  Object.entries(contract.paths).flatMap(([path, methods]) =>
    Object.entries(methods).map(([method, operation]) => [
      operation.operationId,
      { method: method.toUpperCase(), path },
    ]),
  ),
)
await fs.writeFile(
  new URL('../src/api/routes.ts', import.meta.url),
  '// Generated from api/openapi.json.\nexport const routes = ' +
    JSON.stringify(operations, null, 2) +
    ' as const\n',
)
