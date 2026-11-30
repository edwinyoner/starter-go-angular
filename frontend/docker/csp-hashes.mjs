// Calcula los hashes SHA-256 de los scripts en línea del index.html compilado
// (el del tema y el que agrega Angular para cargar el CSS). La CSP los permite
// por hash: así no hace falta 'unsafe-inline' en script-src, que abriría la
// puerta a XSS. Se ejecuta al construir la imagen; si el index.html cambia,
// los hashes se recalculan solos.
//
// Uso: node csp-hashes.mjs <index.html> > csp-hashes.txt
import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';

const html = readFileSync(process.argv[2], 'utf8');
const hashes = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(
  (m) => `'sha256-${createHash('sha256').update(m[1]).digest('base64')}'`,
);
process.stdout.write(hashes.join(' '));
