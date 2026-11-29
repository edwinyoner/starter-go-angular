/** Datos de la empresa (GET /company). Los opcionales llegan como null. */
export interface Company {
  legalName: string;
  tradeName: string;
  systemName: string;
  taxId: string | null;
  tagline: string | null;
  country: string;
  department: string | null;
  province: string | null;
  district: string | null;
  fiscalAddress: string | null;
  email: string | null;
  phone: string | null;
  website: string | null;
  logoUrl: string | null;
  initials: string;
  timezone: string;
  createdAt: string;
  updatedAt: string;
  updatedBy: number | null;
}

/**
 * PUT /company reemplaza TODO (no es parcial): los opcionales se envían como
 * cadena vacía para borrarlos. El logo va aparte (PUT/DELETE /company/logo).
 */
export interface UpdateCompany {
  legalName: string;
  tradeName: string;
  systemName: string;
  taxId: string;
  tagline: string;
  country: string;
  department: string;
  province: string;
  district: string;
  fiscalAddress: string;
  email: string;
  phone: string;
  website: string;
  timezone: string;
}
