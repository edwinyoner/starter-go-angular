import { ChangeDetectionStrategy, Component, DestroyRef, OnInit, computed, inject, linkedSignal, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { Observable, concat, defer, last, of, switchMap } from 'rxjs';

import { ApiError, toApiError } from '../../../core/http/api-error';
import { BrandService } from '../../../core/config/brand.service';
import { DigitsOnly } from '../../../shared/forms/digits-only';
import { applyServerErrors } from '../../../shared/forms/validators';
import { PICTURE_TYPES, checkPicture } from '../../../shared/ui/picture-editor';
import { PageHeader } from '../../../shared/ui/page-header';
import { ToastService } from '../../../shared/ui/toast';
import { CompanyService } from '../company.service';
import { Company, UpdateCompany } from '../company.models';
import {
  ADDRESS,
  BUSINESS_NAME,
  FREE_TEXT,
  PLACE_NAME,
  checkRule,
  errorMessage,
  textRule,
  validCompanyEmail,
  validPhone,
  validRuc,
  validWebsite,
} from '../company-rules';

const BUSINESS_MSG = 'Solo letras, números, espacios y . , & \' " ( ) / -';
const PLACE_MSG = "Solo letras, espacios y . ' -";

/** Cambio de logo pendiente: nada se envía hasta pulsar "Guardar cambios". */
type LogoChange = { kind: 'none' } | { kind: 'upload'; file: File; preview: string } | { kind: 'remove' };

/**
 * Edición de la empresa (GET /company/edit, permiso company.update).
 *
 *   - Nada se guarda hasta pulsar "Guardar cambios", tampoco el logo: elegir
 *     o quitar el logo solo cambia la vista previa. Cancelar lo descarta todo.
 *   - Al guardar: primero el logo (es lo que más puede fallar: el servidor
 *     revisa el contenido real del archivo) y luego los datos con PUT
 *     /company, que reemplaza todo (un opcional vacío borra el dato).
 *   - Cada campo tiene las mismas reglas de largo y contenido que el backend
 *     (company-rules.ts); la API las vuelve a revisar.
 *   - Tras guardar se recarga la marca: login, menú lateral y título de la
 *     pestaña muestran ya el cambio.
 */
@Component({
  selector: 'app-company-edit',
  imports: [ReactiveFormsModule, RouterLink, PageHeader, DigitsOnly],
  templateUrl: './company-edit.html',
  styleUrl: './company-edit.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CompanyEdit implements OnInit {
  private readonly api = inject(CompanyService);
  private readonly brand = inject(BrandService);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);

  protected readonly form = new FormGroup({
    legalName: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, textRule(3, 200, BUSINESS_NAME, BUSINESS_MSG)],
    }),
    tradeName: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, textRule(2, 100, BUSINESS_NAME, BUSINESS_MSG)],
    }),
    // Cómo se llama el sistema (login sin logo, menú, pestaña y correos).
    systemName: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, textRule(2, 100, BUSINESS_NAME, BUSINESS_MSG)],
    }),
    taxId: new FormControl('', {
      nonNullable: true,
      validators: [
        Validators.required,
        checkRule(validRuc, '11 dígitos, empieza con 10, 15, 16, 17 o 20 y con dígito verificador correcto.'),
      ],
    }),
    tagline: new FormControl('', {
      nonNullable: true,
      validators: [textRule(3, 150, FREE_TEXT, 'No puede contener < > ni caracteres de control.')],
    }),
    country: new FormControl('', { nonNullable: true, validators: [Validators.required, textRule(3, 100, PLACE_NAME, PLACE_MSG)] }),
    department: new FormControl('', { nonNullable: true, validators: [textRule(2, 100, PLACE_NAME, PLACE_MSG)] }),
    province: new FormControl('', { nonNullable: true, validators: [textRule(2, 100, PLACE_NAME, PLACE_MSG)] }),
    district: new FormControl('', { nonNullable: true, validators: [textRule(2, 100, PLACE_NAME, PLACE_MSG)] }),
    fiscalAddress: new FormControl('', {
      nonNullable: true,
      validators: [textRule(5, 255, ADDRESS, "Solo letras, números, espacios y . , # ° º / ( ) ' -")],
    }),
    email: new FormControl('', { nonNullable: true, validators: [checkRule(validCompanyEmail, 'Ingresa un correo válido, p. ej. ventas@empresa.pe.')] }),
    phone: new FormControl('', {
      nonNullable: true,
      validators: [checkRule(validPhone, 'De 6 a 15 dígitos; se permiten espacios, guiones, paréntesis y + al inicio.')],
    }),
    website: new FormControl('', {
      nonNullable: true,
      validators: [checkRule(validWebsite, 'Dirección web completa, p. ej. https://empresa.pe.')],
    }),
  });

  protected readonly acceptLogo = PICTURE_TYPES.join(',');

  protected readonly company = signal<Company | null>(null);
  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly error = signal<string | null>(null);

  protected readonly logo = signal<LogoChange>({ kind: 'none' });
  /** Lo que se ve en el recuadro: la vista previa, nada (quitado) o el logo guardado. */
  protected readonly logoSrc = computed(() => {
    const change = this.logo();
    if (change.kind === 'upload') return change.preview;
    if (change.kind === 'remove') return null;
    return this.company()?.logoUrl ?? null;
  });
  protected readonly logoFailed = linkedSignal({ source: this.logoSrc, computation: () => false });

  constructor() {
    // La vista previa es un objectURL: se libera al salir para no dejar
    // la imagen retenida en memoria.
    inject(DestroyRef).onDestroy(() => this.setLogo({ kind: 'none' }));
  }

  ngOnInit(): void {
    this.api.get().subscribe({
      next: (c) => {
        this.company.set(c);
        this.form.setValue({
          legalName: c.legalName,
          tradeName: c.tradeName,
          systemName: c.systemName,
          taxId: c.taxId ?? '',
          tagline: c.tagline ?? '',
          country: c.country,
          department: c.department ?? '',
          province: c.province ?? '',
          district: c.district ?? '',
          fiscalAddress: c.fiscalAddress ?? '',
          email: c.email ?? '',
          phone: c.phone ?? '',
          website: c.website ?? '',
        });
        // Sin RUC (recién sembrada): se marca de entrada para que se vea qué falta.
        if (!c.taxId) this.form.controls.taxId.markAsTouched();
        this.loading.set(false);
      },
      error: (err: unknown) => {
        this.loadError.set(toApiError(err));
        this.loading.set(false);
      },
    });
  }

  protected invalid(name: keyof typeof this.form.controls): boolean {
    const c = this.form.controls[name];
    return c.invalid && c.touched;
  }

  protected message(name: keyof typeof this.form.controls): string {
    return errorMessage(this.form.controls[name]);
  }

  /** Elegir un archivo solo prepara la vista previa; se sube al guardar. */
  protected pickLogo(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = ''; // permite elegir el mismo archivo otra vez
    if (!file) return;
    const problem = checkPicture(file);
    if (problem) {
      this.toast.error(problem);
      return;
    }
    this.setLogo({ kind: 'upload', file, preview: URL.createObjectURL(file) });
  }

  /** Quitar: si había un archivo nuevo sin guardar, solo se descarta; si no, se marca para borrar al guardar. */
  protected removeLogo(): void {
    this.setLogo(this.logo().kind === 'upload' || !this.company()?.logoUrl ? { kind: 'none' } : { kind: 'remove' });
  }

  protected undoLogo(): void {
    this.setLogo({ kind: 'none' });
  }

  private setLogo(next: LogoChange): void {
    const prev = this.logo();
    if (prev.kind === 'upload') URL.revokeObjectURL(prev.preview);
    this.logo.set(next);
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    this.saving.set(true);
    this.error.set(null);

    // Recortar aquí también: así lo que se ve guardado es lo que se envió.
    const v = this.form.getRawValue();
    // La zona horaria no se edita en el panel (Perú: America/Lima por
    // defecto en la base), pero PUT /company reemplaza todo: se reenvía la
    // guardada para no perderla.
    const body: UpdateCompany = {
      ...(Object.fromEntries(Object.entries(v).map(([k, val]) => [k, val.trim()])) as Omit<UpdateCompany, 'timezone'>),
      timezone: this.company()?.timezone ?? 'America/Lima',
    };

    const change = this.logo();
    const logo$: Observable<unknown> =
      change.kind === 'upload' ? this.api.setLogo(change.file) : change.kind === 'remove' ? this.api.removeLogo() : of(null);

    // En orden: logo, datos y marca. concat no empieza un paso hasta que
    // termina el anterior; si uno falla, los siguientes no se envían.
    concat(
      logo$,
      defer(() => {
        // El logo ya quedó guardado: si los datos fallan, no se reenvía.
        this.setLogo({ kind: 'none' });
        return this.api.update(body);
      }),
    )
      .pipe(
        last(),
        switchMap(() => this.brand.load()),
      )
      .subscribe({
        next: () => {
          this.toast.success('Datos de la empresa actualizados.');
          void this.router.navigate(['/company']);
        },
        error: (err: unknown) => {
          const e = toApiError(err);
          this.saving.set(false);
          if (e.validationErrors?.['file']) this.error.set(`Logo: ${e.validationErrors['file']}`);
          else if (!applyServerErrors(this.form, e.validationErrors)) this.error.set(e.message);
        },
      });
  }
}
