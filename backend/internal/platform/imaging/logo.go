package imaging

// LogoSize es el lado mayor del logo guardado. Más que el avatar porque los
// logos suelen ser anchos (texto) y se muestran grandes en el login.
const LogoSize = 800

// ProcessLogo aplica las mismas validaciones y la misma re-codificación que
// ProcessAvatar, con un lado máximo mayor. El logo se guarda tal como se
// subió, con su margen: el login, el menú lateral, el favicon y los correos
// usan el original (decisión del proyecto).
func ProcessLogo(data []byte) (Avatar, error) {
	return process(data, LogoSize)
}
