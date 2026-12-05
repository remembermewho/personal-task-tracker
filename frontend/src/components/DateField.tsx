import { useId, useRef, useState, type FocusEvent, type ReactNode, type RefObject } from 'react'
import {
  DATE_MASK_LENGTH,
  TIME_MASK_LENGTH,
  formatDateInput,
  maskDate,
  maskTime,
  parseDateInput,
  parseTimeInput,
  useDraft,
} from '../lib/datetime'
import { useIsPhone } from '../lib/media'
import { IconButton } from './Button'
import { Calendar } from './Calendar'
import { CalendarIcon, CheckIcon, ClockIcon } from './icons'
import { Modal } from './Modal'
import { Popover } from './Popover'

type Size = 'field' | 'chip'

const frames: Record<Size, string> = {
  field: 'h-control pl-2.5 pr-0.5',
  chip: 'h-chip pl-2 pr-0',
}

const texts: Record<Size, string> = {
  field: 'text-control',
  chip: 'text-meta',
}

type ShellProps = {
  id?: string
  label: string
  text: string
  placeholder: string
  error: string | null
  size: Size
  className: string
  inputRef: RefObject<HTMLInputElement | null>
  onText: (text: string) => void
  onCommit: () => void
  onOpen: () => void
  onLeave: (event: FocusEvent<HTMLDivElement>) => void
  button: ReactNode
}

function FieldShell({ id, label, text, placeholder, error, size, className, inputRef, onText, onCommit, onOpen, onLeave, button }: ShellProps) {
  const errorId = useId()
  return (
    <div className={`inline-flex flex-col ${className}`}>
      <div aria-invalid={error ? true : undefined} className={`input-frame flex w-full items-center gap-1 ${frames[size]}`} onBlur={onLeave}>
        <input
          ref={inputRef}
          id={id}
          aria-label={label}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? errorId : undefined}
          inputMode="numeric"
          autoComplete="off"
          spellCheck={false}
          placeholder={placeholder}
          value={text}
          className={`w-full min-w-0 flex-1 bg-transparent tabular-nums outline-none ${texts[size]}`}
          onChange={(event) => onText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault()
              onCommit()
            } else if (event.key === 'ArrowDown') {
              event.preventDefault()
              onOpen()
            }
          }}
        />
        {button}
      </div>
      {error && (
        <p id={errorId} className="mt-1 w-max max-w-64 text-group text-danger-text">
          {error}
        </p>
      )}
    </div>
  )
}

type DateFieldProps = {
  label: string
  value: string | null
  today: string
  onChange: (value: string | null) => void
  min?: string
  required?: boolean
  size?: Size
  autoOpen?: boolean
  className?: string
  onDismiss?: () => void
  onErrorChange?: (hasError: boolean) => void
}

export function DateField({
  label,
  value,
  today,
  onChange,
  min,
  required = false,
  size = 'field',
  autoOpen = false,
  className = '',
  onDismiss,
  onErrorChange,
}: DateFieldProps) {
  const phone = useIsPhone()
  const [open, setOpen] = useState(autoOpen)
  const [error, setErrorState] = useState<string | null>(null)
  const draft = useDraft(value)
  const anchorRef = useRef<HTMLButtonElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const text = draft.edit?.text ?? formatDateInput(value)

  const setError = (next: string | null) => {
    setErrorState(next)
    onErrorChange?.(next !== null)
  }

  const accept = (next: string | null) => {
    setError(null)
    if (next === value) {
      draft.reset()
      return
    }
    draft.commit(formatDateInput(next))
    onChange(next)
  }

  const commit = (input: string) => {
    if (!input) {
      if (required) setError('Укажите дату')
      else accept(null)
      return
    }
    const parsed = parseDateInput(input)
    if ('error' in parsed) setError(parsed.error)
    else if (min && parsed.value < min) setError('Эта дата уже прошла')
    else accept(parsed.value)
  }

  const closeCalendar = () => {
    setOpen(false)
    requestAnimationFrame(() => {
      if (!inputRef.current?.parentElement?.contains(document.activeElement)) onDismiss?.()
    })
  }

  const select = (next: string | null) => {
    setOpen(false)
    accept(next)
    inputRef.current?.focus()
    onDismiss?.()
  }

  const calendar = <Calendar value={value} today={today} min={min} clearable={!required} onSelect={select} />

  return (
    <>
      <FieldShell
        label={label}
        text={text}
        placeholder="ДД.ММ.ГГГГ"
        error={error}
        size={size}
        className={className}
        inputRef={inputRef}
        onText={(raw) => {
          const masked = maskDate(raw, text)
          draft.type(masked)
          setError(null)
          if (masked.length === DATE_MASK_LENGTH) commit(masked)
        }}
        onCommit={() => commit(text)}
        onOpen={() => setOpen(true)}
        onLeave={(event) => {
          if (open || event.currentTarget.contains(event.relatedTarget as Node | null)) return
          if (draft.edit && !draft.edit.committed) commit(draft.edit.text)
          onDismiss?.()
        }}
        button={
          <IconButton ref={anchorRef} label="Открыть календарь" small={size === 'chip'} aria-expanded={open} onClick={() => setOpen((v) => !v)}>
            <CalendarIcon />
          </IconButton>
        }
      />
      {open &&
        (phone ? (
          <Modal title={label} onClose={closeCalendar}>
            {calendar}
          </Modal>
        ) : (
          <Popover anchorRef={anchorRef} role="dialog" label={label} align="end" onClose={closeCalendar}>
            {calendar}
          </Popover>
        ))}
    </>
  )
}

const TIMES = Array.from({ length: 96 }, (_, i) => `${String(Math.floor(i / 4)).padStart(2, '0')}:${String((i % 4) * 15).padStart(2, '0')}`)

type TimeFieldProps = {
  id?: string
  label: string
  value: string
  onChange: (value: string) => void
  className?: string
  onErrorChange?: (hasError: boolean) => void
}

export function TimeField({ id, label, value, onChange, className = '', onErrorChange }: TimeFieldProps) {
  const [open, setOpen] = useState(false)
  const [error, setErrorState] = useState<string | null>(null)
  const draft = useDraft(value)
  const anchorRef = useRef<HTMLButtonElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const text = draft.edit?.text ?? value
  const nearest = TIMES.findLast((time) => time <= value) ?? TIMES[0]

  const setError = (next: string | null) => {
    setErrorState(next)
    onErrorChange?.(next !== null)
  }

  const commit = (input: string) => {
    const parsed = input ? parseTimeInput(input) : { error: 'Укажите время' }
    if ('error' in parsed) {
      setError(parsed.error)
      return
    }
    setError(null)
    if (parsed.value === value) {
      draft.reset()
      return
    }
    draft.commit(parsed.value)
    onChange(parsed.value)
  }

  return (
    <>
      <FieldShell
        id={id}
        label={label}
        text={text}
        placeholder="ЧЧ:ММ"
        error={error}
        size="field"
        className={className}
        inputRef={inputRef}
        onText={(raw) => {
          const masked = maskTime(raw, text)
          draft.type(masked)
          setError(null)
          if (masked.length === TIME_MASK_LENGTH) commit(masked)
        }}
        onCommit={() => commit(text)}
        onOpen={() => setOpen(true)}
        onLeave={(event) => {
          if (open || event.currentTarget.contains(event.relatedTarget as Node | null)) return
          if (draft.edit && !draft.edit.committed) commit(draft.edit.text)
        }}
        button={
          <IconButton ref={anchorRef} label="Выбрать время" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
            <ClockIcon />
          </IconButton>
        }
      />
      {open && (
        <Popover anchorRef={anchorRef} role="listbox" label={label} align="end" onClose={() => setOpen(false)}>
          {TIMES.map((time) => (
            <button
              key={time}
              type="button"
              role="option"
              aria-selected={time === nearest}
              className="flex h-nav w-full items-center justify-between gap-6 rounded-md px-2 text-left text-body tabular-nums outline-none hover:bg-surface-hover focus:bg-surface-hover"
              onClick={() => {
                setOpen(false)
                commit(time)
                inputRef.current?.focus()
              }}
            >
              {time}
              {time === value && <CheckIcon size={14} className="text-fg-muted" />}
            </button>
          ))}
        </Popover>
      )}
    </>
  )
}
