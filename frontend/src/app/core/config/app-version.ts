/**
 * Versión del sistema que se muestra en el pie de página. Sale de
 * frontend/package.json ("version"): para publicar una versión nueva solo se
 * cambia ahí. Solo se importa ese campo; el resto de package.json no entra al
 * paquete final.
 */
import { version } from '../../../../package.json';

export const APP_VERSION = version;
