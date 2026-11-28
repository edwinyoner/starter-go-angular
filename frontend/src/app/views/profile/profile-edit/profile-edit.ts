import { ChangeDetectionStrategy, Component, DestroyRef, OnInit, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { Observable, concat, defer, filter, last, of, switchMap } from 'rxjs';

import { AuthService } from '../../../core/auth/auth.service';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { toApiError } from '../../../core/http/api-error';
import { DigitsOnly } from '../../../shared/forms/digits-only';
import { applyServerErrors } from '../../../shared/forms/validators';
import { Avatar } from '../../../shared/ui/avatar';
import { PageHeader } from '../../../shared/ui/page-header';
import { PICTURE_TYPES, checkPicture } from '../../../shared/ui/picture-editor';
import { ConfirmService } from '../../../shared/ui/confirm-dialog';
import { ToastService } from '../../../shared/ui/toast';
import { ProfileService } from '../profile.service';

/** Mismo formato que el backend: celular de Perú, 9 dígitos que empiezan por 9. */
const PHONE_PATTERN = /^9\d{8}$/;
/** Errores de la API que pertenecen al campo de correo. */
const EMAIL_CODES = new Set(['EMAIL_TAKEN', 'EMAIL_IN_TRASH']);

/** Cambio de foto pendiente: nada se envía hasta pulsar "Guardar cambios". */
type PictureChange = { kind: 'none' } | { kind: 'upload'; file: File; preview: string } | { kind: 'remove' };

/**
 * Editar mi perfil (GET /profile/edit): nombres, apellidos, celular y foto.
 *
 *   - Igual que el logo de la empresa: elegir o quitar la foto solo cambia la
 *     vista previa; todo se guarda junto al pulsar "Guardar cambios" y
 *     Cancelar lo descarta.
 *   - Orden al guardar: primero la foto (el servidor revisa el contenido real
 *     del archivo, es lo que más puede fallar), luego los datos y al final se
 *     recarga /users/me: el menú lateral y la barra se actualizan solos.
 *   - El correo propio se edita aquí con cualquier rol activo (decisión del
 *     proyecto). Cambiarlo deja
 *     la cuenta sin verificar y cierra la sesión: se confirma antes y luego
 *     se termina la sesión con EMAIL_CHANGED. Los roles no se editan aquí.
 */
@Component({
  selector: 'app-profile-edit',
  imports: [ReactiveFormsModule, RouterLink, PageHeader, Avatar, DigitsOnly],
  templateUrl: './profile-edit.html',
  styleUrl: './profile-edit.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfileEdit implements OnInit {
  private readonly api = inject(ProfileService);
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);
  private readonly confirm = inject(ConfirmService);

  protected readonly user = this.currentUser.user;
  protected readonly acceptPicture = PICTURE_TYPES.join(',');

  protected readonly form = new FormGroup({
    firstName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.minLength(2), Validators.maxLength(100)] }),
    lastName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.minLength(2), Validators.maxLength(100)] }),
    phoneNumber: new FormControl('', { nonNullable: true, validators: [Validators.pattern(PHONE_PATTERN)] }),
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email, Validators.maxLength(255)] }),
  });

  protected readonly saving = signal(false);
  protected readonly error = signal<string | null>(null);

  protected readonly picture = signal<PictureChange>({ kind: 'none' });
  /** Lo que se ve: la vista previa, nada (quitada) o la foto guardada. */
  protected readonly pictureSrc = computed(() => {
    const change = this.picture();
    if (change.kind === 'upload') return change.preview;
    if (change.kind === 'remove') return null;
    return this.user()?.profilePicture ?? null;
  });

  constructor() {
    // La vista previa es un objectURL: se libera al salir.
    inject(DestroyRef).onDestroy(() => this.setPicture({ kind: 'none' }));
  }

  ngOnInit(): void {
    const u = this.user();
    if (u) this.form.setValue({ firstName: u.firstName, lastName: u.lastName, phoneNumber: u.phoneNumber ?? '', email: u.email });
  }

  /** ¿Cambió el correo? Sin distinguir mayúsculas, como la API. */
  private emailChanged(): boolean {
    const c = this.form.controls.email;
    return c.value.trim().toLowerCase() !== (this.user()?.email ?? '').toLowerCase();
  }

  protected invalid(name: keyof typeof this.form.controls): boolean {
    const c = this.form.controls[name];
    return c.invalid && c.touched;
  }

  /** Elegir un archivo solo prepara la vista previa; se sube al guardar. */
  protected pickPicture(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = ''; // permite elegir el mismo archivo otra vez
    if (!file) return;
    const problem = checkPicture(file);
    if (problem) {
      this.toast.error(problem);
      return;
    }
    this.setPicture({ kind: 'upload', file, preview: URL.createObjectURL(file) });
  }

  protected removePicture(): void {
    this.setPicture({ kind: 'remove' });
  }

  protected undoPicture(): void {
    this.setPicture({ kind: 'none' });
  }

  private setPicture(next: PictureChange): void {
    const prev = this.picture();
    if (prev.kind === 'upload') URL.revokeObjectURL(prev.preview);
    this.picture.set(next);
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    const emailChanged = this.emailChanged();
    const newEmail = this.form.controls.email.value.trim();
    // Cambiar el correo propio cierra la sesión: primero se confirma.
    const go: Observable<boolean> = emailChanged
      ? this.confirm.ask({
          title: 'Cambiar tu correo',
          message: `Se cerrará tu sesión y te enviaremos un enlace a ${newEmail}. Hasta verificarlo no podrás entrar: revisa que esté bien escrito.`,
          confirmText: 'Cambiar y cerrar sesión',
          kind: 'edit',
          icon: 'fa-solid fa-envelope',
        })
      : of(true);
    go.pipe(filter(Boolean)).subscribe(() => this.save(emailChanged, newEmail));
  }

  private save(emailChanged: boolean, newEmail: string): void {
    this.saving.set(true);
    this.error.set(null);

    const v = this.form.getRawValue();
    const change = this.picture();
    const picture$: Observable<unknown> =
      change.kind === 'upload' ? this.api.setPicture(change.file) : change.kind === 'remove' ? this.api.removePicture() : of(null);

    // En orden: foto, datos y /users/me. Si un paso falla, los siguientes no se envían.
    concat(
      picture$,
      defer(() => {
        // La foto ya quedó guardada: si los datos fallan, no se reenvía.
        this.setPicture({ kind: 'none' });
        return this.form.dirty
          ? this.api.update({
              firstName: v.firstName.trim(),
              lastName: v.lastName.trim(),
              phoneNumber: v.phoneNumber.trim(),
              ...(emailChanged ? { email: newEmail } : {}),
            })
          : of(null);
      }),
    )
      .pipe(
        last(),
        // Con el correo cambiado la sesión ya no vale: no se recarga /users/me.
        switchMap(() => (emailChanged ? of(null) : this.auth.loadMe())),
      )
      .subscribe({
        next: () => {
          if (emailChanged) {
            this.auth.endSession('EMAIL_CHANGED');
            return;
          }
          this.toast.success('Tu perfil fue actualizado.');
          void this.router.navigate(['/profile']);
        },
        error: (err: unknown) => {
          const e = toApiError(err);
          this.saving.set(false);
          if (e.validationErrors?.['file']) this.error.set(`Foto: ${e.validationErrors['file']}`);
          else if (e.code && EMAIL_CODES.has(e.code)) {
            this.form.controls.email.setErrors({ server: e.message });
            this.form.controls.email.markAsTouched();
          }
          else if (!applyServerErrors(this.form, e.validationErrors)) this.error.set(e.message);
        },
      });
  }
}
