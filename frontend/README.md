# Frontend (Angular)

Panel administrativo de la plantilla. Angular 22, componentes standalone,
TypeScript estricto y CSS puro (sin frameworks de UI).

## Requisitos

- Node 24 (ver `.nvmrc` en la raíz: `nvm use`).

## Comandos

```bash
npm install
npm start          # servidor de desarrollo en http://localhost:4200
npm run build      # compilación de producción en dist/
npm test           # pruebas
```

## Dónde cambiar la marca de un cliente

- `src/app/core/config/brand.ts`: nombre, iniciales y textos.
- `src/styles/tokens.css`: colores (bloque "Marca") y modo oscuro.
- `src/environments/`: URL de la API.

En desarrollo, la ruta `/design-system` muestra todos los componentes en el
tema actual.
