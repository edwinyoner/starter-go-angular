// Modelos de la sesión: lo que envía y devuelve la API de autenticación y
// el usuario actual. Solo tipos (sin lógica), compartidos por servicios,
// guards y vistas.

export interface LoginRequest {
  email: string;
  password: string;
  /** Obligatorio: el rol con el que se entra (la API rechaza el vacío). */
  selectedRole: string;
  /** true: sesión larga (JWT_REFRESH_REMEMBER_TTL) que sobrevive al cierre del navegador. */
  rememberMe: boolean;
}

/** Respuesta de login y refresh. */
export interface SessionResponse {
  accessToken: string;
  refreshToken: string;
  tokenType: string;
  expiresIn: number;
  activeRole: string;
}

/** Rol tal como lo devuelve la API dentro del usuario. */
export interface UserRole {
  id: number;
  name: string;
  displayName: string;
  description: string | null;
  /** false: rol desactivado. Sigue asignado, pero no sirve para entrar ni para cambiar de perfil. */
  active: boolean;
}

/** Respuesta de GET /users/me: datos del usuario, rol activo y permisos actuales. */
export interface CurrentUser {
  id: number;
  firstName: string;
  lastName: string;
  fullName: string;
  email: string;
  phoneNumber: string | null;
  profilePicture: string | null;
  status: boolean;
  emailVerified: boolean;
  roles: UserRole[];
  activeRole: string;
  activePermissions: string[];
  /** Fechas ISO de la cuenta (GET /users/me ya las enviaba). */
  createdAt: string;
  updatedAt: string;
}
