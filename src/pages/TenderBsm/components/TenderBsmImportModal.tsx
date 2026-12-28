import { useMemo, useState } from 'react';
import type { FC } from 'react';
import { Alert, Button, Form, Modal, Select, Typography, Upload } from 'antd';
import { DownloadOutlined, UploadOutlined } from '@ant-design/icons';
import type { ITenderBsmImportPayload, ITenderBsmImportRow } from '../../../lib/api/tenderBsm';
import type { ICostRefs } from '../hooks/useTenderBsm';
import { parseBsmExcel } from '../utils/parseBsmExcel';
import type { IParsedBsmExcel } from '../utils/parseBsmExcel';
import { downloadBsmImportTemplate } from '../utils/bsmImportTemplate';
import {
  buildBsmCostIndex,
  getBsmCostIds,
  groupBsmCostTexts,
  normalizeCostLabel,
} from '../utils/resolveBsmCost';
import type { BsmCostPicks } from '../utils/resolveBsmCost';
import { TenderBsmImportCosts } from './TenderBsmImportCosts';
import styles from '../TenderBsm.module.css';

const { Text } = Typography;

const SKIPPED_PREVIEW = 20;

interface IParsedFile {
  fileName: string;
  parsed: IParsedBsmExcel;
}

interface ITenderBsmImportModalProps {
  open: boolean;
  costRefs: ICostRefs;
  /** Предзаполнение: реальная детализация из фильтра затраты. */
  defaultDetailId?: string;
  confirmLoading: boolean;
  onCancel: () => void;
  /** fileSkipped — строки, пропущенные при чтении файла (для итогового сообщения). */
  onSubmit: (payload: ITenderBsmImportPayload, fileSkipped: number) => Promise<boolean>;
}

/** Импорт строк БСМ из Excel: разбор в браузере, на сервер уходят готовые строки. */
export const TenderBsmImportModal: FC<ITenderBsmImportModalProps> = ({
  open,
  costRefs,
  defaultDetailId,
  confirmLoading,
  onCancel,
  onSubmit,
}) => {
  const [file, setFile] = useState<IParsedFile | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showSkipped, setShowSkipped] = useState(false);
  // undefined — пользователь выбор не трогал, действует предзаполнение; null — очистил.
  const [pickedDetailId, setPickedDetailId] = useState<string | null | undefined>(undefined);
  const detailId = pickedDetailId === undefined ? defaultDetailId : (pickedDetailId ?? undefined);

  const [costPicks, setCostPicks] = useState<BsmCostPicks>({});

  const detailOptions = useMemo(
    () => costRefs.details.map((d) => ({ value: d.value, label: d.fullLabel })),
    [costRefs.details],
  );
  const costIndex = useMemo(() => buildBsmCostIndex(costRefs.details), [costRefs.details]);
  const costGroups = useMemo(() => groupBsmCostTexts(file?.parsed.rows ?? [], costIndex), [file, costIndex]);

  const reset = () => {
    setFile(null);
    setError(null);
    setShowSkipped(false);
    setPickedDetailId(undefined);
    setCostPicks({});
  };

  const handleFile = async (raw: File) => {
    setShowSkipped(false);
    setCostPicks({});
    try {
      const parsed = parseBsmExcel(await raw.arrayBuffer());
      setFile({ fileName: raw.name, parsed });
      setError(null);
    } catch (e) {
      setFile(null);
      setError(e instanceof Error ? e.message : 'Не удалось прочитать файл');
    }
  };

  const handleOk = async () => {
    if (!file || file.parsed.rows.length === 0) return;
    // Только поля контракта: номер строки и текст затраты на сервер не уходят.
    const rows = file.parsed.rows.map(({ name, unit_code, price_per_unit, quote_link, costText }) => {
      const row: ITenderBsmImportRow = { name, unit_code, price_per_unit, quote_link };
      const ids = getBsmCostIds(costGroups.get(normalizeCostLabel(costText)), costPicks);
      if (ids.length > 0) row.detail_cost_category_ids = ids;
      return row;
    });
    const payload: ITenderBsmImportPayload = { rows };
    if (detailId) payload.detail_cost_category_id = detailId;
    if (await onSubmit(payload, file.parsed.skipped.length)) onCancel();
  };

  const skipped = file?.parsed.skipped ?? [];

  return (
    <Modal
      open={open}
      title="Импорт из Excel"
      okText="Импортировать"
      cancelText="Отмена"
      okButtonProps={{ disabled: !file || file.parsed.rows.length === 0 }}
      confirmLoading={confirmLoading}
      onOk={handleOk}
      onCancel={onCancel}
      afterClose={reset}
      destroyOnClose
      maskClosable={false}
      rootClassName={styles.modalRoot}
    >
      <Text type="secondary" className={styles.wrapText}>
        Колонки файла: Наименование, Ед. изм., Цена, Затрата на строительство (или две: категория и детализация),
        Ссылка на КП
      </Text>
      <div className={`${styles.actions} ${styles.importActions}`}>
        <Upload
          accept=".xlsx,.xls"
          maxCount={1}
          showUploadList={false}
          beforeUpload={(raw) => {
            void handleFile(raw);
            return false;
          }}
        >
          <Button icon={<UploadOutlined />}>{file ? 'Выбрать другой файл' : 'Выбрать файл'}</Button>
        </Upload>
        <Button
          type="link"
          icon={<DownloadOutlined />}
          disabled={costRefs.details.length === 0}
          onClick={() => downloadBsmImportTemplate(costRefs.details)}
        >
          Скачать шаблон
        </Button>
      </div>
      {error && <Alert className={styles.importAlert} type="error" showIcon message={error} />}
      {file && (
        <div className={styles.importInfo}>
          <Text strong className={styles.wrapText}>
            {file.fileName}
          </Text>
          <Text>Строк с материалами: {file.parsed.rows.length}</Text>
          {skipped.length > 0 && (
            <>
              <Text type="warning">
                Пропущено при чтении (нет наименования или неверная цена): {skipped.length}
              </Text>
              <Button type="link" className={styles.importToggle} onClick={() => setShowSkipped((v) => !v)}>
                {showSkipped ? 'Скрыть список' : 'Показать список'}
              </Button>
              {showSkipped && (
                <ul className={styles.skipList}>
                  {skipped.slice(0, SKIPPED_PREVIEW).map((item) => (
                    <li key={item.row}>
                      Строка {item.row}: {item.reason}
                    </li>
                  ))}
                  {skipped.length > SKIPPED_PREVIEW && <li>… и ещё {skipped.length - SKIPPED_PREVIEW}</li>}
                </ul>
              )}
            </>
          )}
        </div>
      )}
      <Form layout="vertical" className={styles.importForm}>
        <Form.Item
          label="Затрата для новых строк, у которых её нет в файле"
          extra={
            <Text type="secondary">
              У совпавших по наименованию (без учёта регистра, пробелов и знаков) обновятся цена, ед. изм., ссылка
              на КП и затрата, если она указана в файле
            </Text>
          }
        >
          <Select
            showSearch
            allowClear
            value={detailId}
            onChange={(value: string | undefined) => setPickedDetailId(value ?? null)}
            options={detailOptions}
            optionFilterProp="label"
            placeholder="Без затраты"
            popupMatchSelectWidth={false}
            virtual={false}
            classNames={{ popup: { root: styles.filterPopup } }}
          />
        </Form.Item>
      </Form>
      {file && file.parsed.rows.length > 0 && (
        <TenderBsmImportCosts
          rows={file.parsed.rows}
          hasCostColumn={file.parsed.hasCostColumn}
          groups={costGroups}
          picks={costPicks}
          details={costRefs.details}
          defaultDetailId={detailId}
          onPick={(key, id) => setCostPicks((prev) => ({ ...prev, [key]: id }))}
        />
      )}
    </Modal>
  );
};
