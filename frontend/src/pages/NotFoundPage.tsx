import { Link } from 'react-router'
import { Page } from '../components/ui'
import { buttonClass } from '../lib/button'

export function NotFoundPage() {
  return (
    <Page>
      <div className="flex flex-col items-center pt-16 text-center">
        <p className="text-huge font-semibold text-fg-subtle tabular-nums">404</p>
        <h1 className="mt-2 text-lead font-medium">Страница не найдена</h1>
        <p className="mt-1 text-lead text-fg-muted">Возможно, она была удалена или ссылка устарела</p>
        <Link to="/" className={`mt-5 ${buttonClass()}`}>
          На главную
        </Link>
      </div>
    </Page>
  )
}
