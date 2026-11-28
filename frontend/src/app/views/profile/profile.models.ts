// Modelos del módulo profile: la forma de los datos que intercambia con la API.
// Solo tipos (sin lógica); el servicio y las pantallas los importan de aquí.

export interface UpdateProfile {
  firstName: string;
  lastName: string;
  /** Cadena vacía = quitar el celular. */
  phoneNumber: string;
  /** Solo si cambió (y con ADMIN activo): deja el correo sin verificar y cierra la sesión. */
  email?: string;
}

export interface ChangePassword {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
}
