import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { Company, UpdateCompany } from './company.models';

const API = `${environment.apiUrl}/company`;

/**
 * Empresa: un único registro editable. Leer pide company.read y modificar
 * company.update. La marca pública (login) no está aquí: la carga
 * BrandService desde /company/public.
 */
@Injectable({ providedIn: 'root' })
export class CompanyService {
  private readonly http = inject(HttpClient);

  get(): Observable<Company> {
    return this.http.get<Company>(API);
  }

  update(body: UpdateCompany): Observable<Company> {
    return this.http.put<Company>(API, body);
  }

  setLogo(file: File): Observable<Company> {
    const form = new FormData();
    form.append('file', file);
    return this.http.put<Company>(`${API}/logo`, form);
  }

  removeLogo(): Observable<Company> {
    return this.http.delete<Company>(`${API}/logo`);
  }
}
