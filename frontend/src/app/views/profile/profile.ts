import { ChangeDetectionStrategy, Component, OnInit, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Observable, switchMap } from 'rxjs';

import { toApiError } from '../../core/http/api-error';
import { AuthService } from '../../core/auth/auth.service';
import { CurrentUserService } from '../../core/auth/current-user.service';
import { PASSWORD_POLICY_MESSAGE, applyServerErrors, matchFields, passwordPolicy } from '../../shared/forms/validators';
import { PageHeader } from '../../shared/ui/page-header';
import { PasswordInput } from '../../shared/ui/password-input';
import { PictureEditor } from '../../shared/ui/picture-editor';
import { ToastService } from '../../shared/ui/toast';
import { actionLabel, groupByModule } from '../permissions/permission-groups';
import { ProfileService } from './profile.service';

/** Mismo formato que el backend: celular de Perú, 9 dígitos que empiezan por 9. */
const PHONE_PATTERN = /^9\d{8}$/;

/**
 * Mi perfil.
 *
 *   - Los datos salen de CurrentUserService (GET /users/me), la única fuente
 *     del usuario actual; tras cada cambio se vuelve a pedir, y así el menú
 *     lateral y la barra superior se actualizan solos.
 *   - Correo y roles se muestran pero no se editan aquí: solo los cambia un
 *     administrador (la API no los acepta en /auth/profile).
 *   - Cambiar la contraseña cierra todas las sesiones en la API, incluida
 *     esta; por eso al terminar se lleva al login con el motivo.
 */
@Component({
  selector: 'app-profile',
  imports: [ReactiveFormsModule, PageHeader, PasswordInput, PictureEditor],
  templateUrl: './profile.html',
  styleUrl: './profile.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Profile implements OnInit {
  private readonly api = inject(ProfileService);
  private readonly auth = inject(AuthService);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);

  protected readonly user = this.currentUser.user;
  protected readonly activeRole = this.currentUser.activeRole;
  protected readonly policy = PASSWORD_POLICY_MESSAGE;
  protected readonly label = actionLabel;

  /** Permisos del rol activo agrupados por módulo (solo nombres: no hace falta el catálogo). */
  protected readonly permissionGroups = computed(() =>
    groupByModule(
      (this.user()?.activePermissions ?? []).map((name, i) => ({
        id: i,
        name,
        description: null,
        module: name.split('.')[0],
      })),
    ),
  );

  protected readonly profileForm = new FormGroup({
    firstName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.minLength(2), Validators.maxLength(100)] }),
    lastName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.minLength(2), Validators.maxLength(100)] }),
    phoneNumber: new FormControl('', { nonNullable: true, validators: [Validators.pattern(PHONE_PATTERN)] }),
  });

  protected readonly passwordForm = new FormGroup(
    {
      currentPassword: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
      newPassword: new FormControl('', { nonNullable: true, validators: [Validators.required, passwordPolicy] }),
      confirmPassword: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    },
    { validators: matchFields('newPassword', 'confirmPassword') },
  );

  protected readonly savingProfile = signal(false);
  protected readonly savingPassword = signal(false);
  protected readonly pictureBusy = signal(false);
  protected readonly profileError = signal<string | null>(null);
  protected readonly passwordError = signal<string | null>(null);

  ngOnInit(): void {
    this.resetProfile();
  }

  /** Carga el formulario con los datos actuales (también sirve para "Descartar"). */
  protected resetProfile(): void {
    const u = this.user();
    if (!u) return;
    this.profileForm.reset({ firstName: u.firstName, lastName: u.lastName, phoneNumber: u.phoneNumber ?? '' });
    this.profileError.set(null);
  }

  protected invalid(form: FormGroup, name: string): boolean {
    const c = form.get(name)!;
    return c.invalid && c.touched;
  }

  protected mismatch(): boolean {
    return this.passwordForm.hasError('mismatch') && this.passwordForm.controls.confirmPassword.touched;
  }

  protected saveProfile(): void {
    if (this.profileForm.invalid || this.savingProfile()) {
      this.profileForm.markAllAsTouched();
      return;
    }
    this.savingProfile.set(true);
    this.profileError.set(null);
    const v = this.profileForm.getRawValue();
    this.api
      .update({ firstName: v.firstName.trim(), lastName: v.lastName.trim(), phoneNumber: v.phoneNumber.trim() })
      .pipe(switchMap(() => this.auth.loadMe()))
      .subscribe({
        next: () => {
          this.savingProfile.set(false);
          this.resetProfile();
          this.toast.success('Tus datos fueron actualizados.');
        },
        error: (err: unknown) => {
          this.savingProfile.set(false);
          const e = toApiError(err);
          if (!applyServerErrors(this.profileForm, e.validationErrors)) this.profileError.set(e.message);
        },
      });
  }

  protected changePassword(): void {
    if (this.passwordForm.invalid || this.savingPassword()) {
      this.passwordForm.markAllAsTouched();
      return;
    }
    this.savingPassword.set(true);
    this.passwordError.set(null);
    this.api.changePassword(this.passwordForm.getRawValue()).subscribe({
      // Las sesiones ya no valen: se cierra esta con el motivo, y el login
      // muestra "Tu contraseña fue cambiada. Inicia sesión con la nueva."
      next: () => this.auth.endSession('PASSWORD_CHANGED'),
      error: (err: unknown) => {
        this.savingPassword.set(false);
        const e = toApiError(err);
        if (!applyServerErrors(this.passwordForm, e.validationErrors)) this.passwordError.set(e.message);
      },
    });
  }

  protected uploadPicture(file: File): void {
    this.pictureRequest(this.api.setPicture(file), 'Foto actualizada.');
  }

  protected removePicture(): void {
    this.pictureRequest(this.api.removePicture(), 'Foto eliminada.');
  }

  protected pictureInvalid(message: string): void {
    this.toast.error(message);
  }

  private pictureRequest(request: Observable<void>, message: string): void {
    this.pictureBusy.set(true);
    request.pipe(switchMap(() => this.auth.loadMe())).subscribe({
      next: () => {
        this.pictureBusy.set(false);
        this.toast.success(message);
      },
      error: (err: unknown) => {
        this.pictureBusy.set(false);
        const e = toApiError(err);
        this.toast.error(e.validationErrors?.['file'] ?? e.message);
      },
    });
  }
}
