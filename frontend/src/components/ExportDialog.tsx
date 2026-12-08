import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { downloadFile } from '../api/client'
import type { Project } from '../api/types'
import { toast } from '../lib/toast'
import { Button } from './Button'
import { DownloadIcon } from './icons'
import { Modal } from './Modal'
import { SettingsSection } from './SettingsSection'
import { Checkbox } from './ui'

function useDownload() {
  return useMutation({
    mutationFn: downloadFile,
    onSuccess: () => toast.success('Файл скачан'),
  })
}

export function ExportDialog({ project, onClose }: { project: Project; onClose: () => void }) {
  const [includeDone, setIncludeDone] = useState(true)
  const download = useDownload()

  const start = () => {
    download.mutate(`/export/projects/${project.id}?include_done=${includeDone ? 1 : 0}`, { onSuccess: onClose })
  }

  return (
    <Modal title="Выгрузить в Excel" onClose={onClose}>
      <p className="text-body text-fg-muted">
        Задачи проекта <span className="font-medium text-fg">«{project.name}»</span> попадут в файл .xlsx: по строке на задачу, со сроками, статусами
        и исполнителями.
      </p>
      <div className="mt-4">
        <Checkbox checked={includeDone} onChange={setIncludeDone}>
          Включить выполненные
        </Checkbox>
      </div>
      <div className="mt-5 flex justify-end gap-2">
        <Button onClick={onClose}>Отмена</Button>
        <Button variant="primary" icon={<DownloadIcon size={14} />} loading={download.isPending} onClick={start}>
          Скачать
        </Button>
      </div>
    </Modal>
  )
}

export function DataSection() {
  const [includeDone, setIncludeDone] = useState(true)
  const [includeArchived, setIncludeArchived] = useState(false)
  const download = useDownload()

  return (
    <SettingsSection title="Данные" description="Все проекты, где вы владелец или участник, включая «Входящие».">
      <div className="flex flex-col items-start gap-3">
        <Checkbox checked={includeDone} onChange={setIncludeDone}>
          Включить выполненные
        </Checkbox>
        <Checkbox checked={includeArchived} onChange={setIncludeArchived}>
          Включить архивные проекты
        </Checkbox>
        <Button
          className="mt-1"
          icon={<DownloadIcon size={14} />}
          loading={download.isPending}
          onClick={() => download.mutate(`/export/all?include_done=${includeDone ? 1 : 0}&include_archived=${includeArchived ? 1 : 0}`)}
        >
          Выгрузить все задачи
        </Button>
      </div>
    </SettingsSection>
  )
}
