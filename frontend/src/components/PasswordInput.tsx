import { useState, type ComponentProps } from 'react'
import { IconButton } from './Button'
import { EyeIcon } from './icons'

export function PasswordInput(props: Omit<ComponentProps<'input'>, 'type' | 'className'>) {
  const [visible, setVisible] = useState(false)
  return (
    <div className="relative">
      <input {...props} type={visible ? 'text' : 'password'} className="input pr-10 [&::-ms-reveal]:hidden" />
      <span className="absolute inset-y-0 right-0.5 flex items-center">
        <IconButton
          label={visible ? 'Скрыть пароль' : 'Показать пароль'}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => setVisible((v) => !v)}
        >
          <EyeIcon crossed={visible} />
        </IconButton>
      </span>
    </div>
  )
}
