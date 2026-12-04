export const MIN_PASSWORD_LENGTH = 8

export function validateNewPassword(password: string, repeat: string): string | null {
  if (password.length < MIN_PASSWORD_LENGTH) {
    return `Пароль должен быть не короче ${MIN_PASSWORD_LENGTH} символов`
  }
  if (password !== repeat) {
    return 'Пароли не совпадают'
  }
  return null
}
