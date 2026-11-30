import { FC, ReactNode, useState } from 'react';
import { Alert, App, Button, DatePicker, Input, Select, Tabs, Upload } from 'antd';
import type { UploadFile } from 'antd/es/upload/interface';
import { UploadOutlined } from '@ant-design/icons';
import type { Dayjs } from 'dayjs';
import { getQaErrorInfo } from '../../../../lib/api/tenderQa';
import { createQaImportEmail, uploadQaImportXlsx } from '../../../../lib/api/tenderQaImports';
import type { IQaImportResult, IQaPackage, IQaXlsxUpload } from '../../../../lib/api/tenderQaPackages.types';
import { packageOptions } from './importMeta';
import { MAX_ATTACHMENT_BYTES, safeHref } from './qaFormat';
import styles from './qaPackages.module.css';

export const DUPLICATE_SOURCE_TEXT = 'Этот источник уже загружался — открыт предыдущий разбор';
const MAX_EMAIL_CHARS = 100_000;

interface IImportSourceStepProps {
  tenderNumber: string;
  packages: IQaPackage[];
  onXlsx: (upload: IQaXlsxUpload) => void;
  onEmail: (result: IQaImportResult) => void;
}

const FieldLabel: FC<{ text: string; children: ReactNode }> = ({ text, children }) => (
  <label className={styles.stack}>
    <span>{text}</span>
    {children}
  </label>
);

/** Шаг 1: источник — Excel (≤ 15 МБ) или текст письма. */
export const ImportSourceStep: FC<IImportSourceStepProps> = ({ tenderNumber, packages, onXlsx, onEmail }) => {
  const { message } = App.useApp();
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [from, setFrom] = useState('');
  const [subject, setSubject] = useState('');
  const [emailDate, setEmailDate] = useState<Dayjs | null>(null);
  const [receivedAt, setReceivedAt] = useState<Dayjs | null>(null);
  const [link, setLink] = useState('');
  const [text, setText] = useState('');
  const [packageId, setPackageId] = useState<string | undefined>(undefined);

  const fileList: UploadFile[] = file ? [{ uid: file.name, name: file.name, status: 'done' }] : [];

  const pickFile = (picked: File): false => {
    if (!/\.(xlsx|xlsm)$/i.test(picked.name)) {
      message.error('Нужен файл Excel (.xlsx или .xlsm)');
    } else if (picked.size > MAX_ATTACHMENT_BYTES) {
      message.error('Файл больше 15 МБ');
    } else {
      setFile(picked);
    }
    return false;
  };

  const uploadFile = async () => {
    if (!file) return;
    setBusy(true);
    try {
      const upload = await uploadQaImportXlsx(tenderNumber, file);
      if (upload.duplicate) message.info(DUPLICATE_SOURCE_TEXT);
      onXlsx(upload);
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setBusy(false);
    }
  };

  const submitEmail = async () => {
    if (!text.trim()) {
      message.warning('Вставьте текст письма');
      return;
    }
    const trimmedLink = link.trim();
    if (trimmedLink && !safeHref(trimmedLink)) {
      message.warning('Ссылка на оригинал должна начинаться с http:// или https://');
      return;
    }
    setBusy(true);
    try {
      const result = await createQaImportEmail(tenderNumber, {
        from: from.trim() || undefined,
        subject: subject.trim() || undefined,
        email_date: emailDate ? emailDate.format() : undefined,
        received_at: receivedAt ? receivedAt.format() : undefined,
        link: trimmedLink || undefined,
        text,
        package_id: packageId,
      });
      if (result.duplicate) message.info(DUPLICATE_SOURCE_TEXT);
      onEmail(result);
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setBusy(false);
    }
  };

  const excelTab = (
    <div className={styles.stack}>
      <Upload
        accept=".xlsx,.xlsm"
        maxCount={1}
        fileList={fileList}
        beforeUpload={pickFile}
        onRemove={() => setFile(null)}
      >
        <Button icon={<UploadOutlined />}>Выбрать файл Excel (.xlsx, .xlsm)</Button>
      </Upload>
      <span className={styles.muted}>Размер файла — до 15 МБ. Формулы и макросы не выполняются.</span>
      <div>
        <Button type="primary" disabled={!file} loading={busy} onClick={() => void uploadFile()}>
          Загрузить и продолжить
        </Button>
      </div>
    </div>
  );

  const emailTab = (
    <div className={styles.stack}>
      <FieldLabel text="Отправитель">
        <Input value={from} allowClear maxLength={300} onChange={(e) => setFrom(e.target.value)} />
      </FieldLabel>
      <FieldLabel text="Тема">
        <Input value={subject} allowClear maxLength={500} onChange={(e) => setSubject(e.target.value)} />
      </FieldLabel>
      <FieldLabel text="Дата письма">
        <DatePicker
          className={styles.fullWidth}
          showTime={{ format: 'HH:mm' }}
          format="DD.MM.YYYY HH:mm"
          value={emailDate}
          onChange={setEmailDate}
        />
      </FieldLabel>
      <FieldLabel text="Дата получения">
        <DatePicker
          className={styles.fullWidth}
          showTime={{ format: 'HH:mm' }}
          format="DD.MM.YYYY HH:mm"
          value={receivedAt}
          onChange={setReceivedAt}
        />
      </FieldLabel>
      <FieldLabel text="Ссылка на оригинал">
        <Input value={link} allowClear maxLength={1000} placeholder="https://…" onChange={(e) => setLink(e.target.value)} />
      </FieldLabel>
      <FieldLabel text="Пакет (необязательно)">
        <Select
          className={styles.fullWidth}
          value={packageId}
          options={packageOptions(packages)}
          allowClear
          placeholder="Если письмо — ответ на пакет"
          onChange={(v?: string) => setPackageId(v)}
        />
      </FieldLabel>
      <FieldLabel text="Текст письма">
        <Input.TextArea
          value={text}
          allowClear
          showCount
          maxLength={MAX_EMAIL_CHARS}
          autoSize={{ minRows: 8, maxRows: 20 }}
          placeholder="Вставьте текст письма с ответами. Нумерация «1.», «2)» или «Ответ 3» помогает сопоставить ответы с вопросами."
          onChange={(e) => setText(e.target.value)}
        />
      </FieldLabel>
      <div>
        <Button type="primary" disabled={!text.trim()} loading={busy} onClick={() => void submitEmail()}>
          Разобрать письмо
        </Button>
      </div>
    </div>
  );

  return (
    <div className={styles.stack}>
      <Alert type="info" showIcon message="Ответы сначала попадают в предпросмотр — в вопросы они записываются только после подтверждения." />
      <Tabs
        items={[
          { key: 'excel', label: 'Excel', children: excelTab },
          { key: 'email', label: 'Текст письма', children: emailTab },
        ]}
      />
    </div>
  );
};
