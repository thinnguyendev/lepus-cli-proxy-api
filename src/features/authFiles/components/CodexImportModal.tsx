import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { Modal } from '@/components/ui/Modal';
import { IconFileText, IconUpload } from '@/components/ui/icons';
import { authFilesApi, type Codex9RouterImportResponse } from '@/services/api';
import styles from './CodexImportModal.module.scss';

export type CodexImportModalProps = {
  open: boolean;
  onClose: () => void;
  onImported: () => void;
};

const PLACEHOLDER = `[
  {
    "accessToken": "eyJhbGc...",
    "refreshToken": "rt_...",
    "idToken": "eyJhbGc...",
    "email": "user@example.com"
  }
]`;

export function CodexImportModal({ open, onClose, onImported }: CodexImportModalProps) {
  const { t } = useTranslation();
  const [jsonText, setJsonText] = useState('');
  const [fileName, setFileName] = useState('');
  const [parseError, setParseError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<Codex9RouterImportResponse | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!open) return;
    setJsonText('');
    setFileName('');
    setParseError('');
    setSubmitting(false);
    setResult(null);
  }, [open]);

  const handleChooseFile = () => {
    fileInputRef.current?.click();
  };

  const handleFileChange = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    if (!file.name.toLowerCase().endsWith('.json')) {
      setParseError(
        t('auth_files.codex_import_invalid_file', {
          defaultValue: 'Please select a .json file.',
        })
      );
      return;
    }
    try {
      const text = await file.text();
      setJsonText(text);
      setFileName(file.name);
      setParseError('');
      setResult(null);
    } catch (err: unknown) {
      setParseError(err instanceof Error ? err.message : String(err));
    }
  };

  const handleSubmit = async () => {
    const text = jsonText.trim();
    if (!text) {
      setParseError(
        t('auth_files.codex_import_empty', {
          defaultValue: 'Paste 9Router Codex JSON or choose a JSON file first.',
        })
      );
      return;
    }

    let payload: unknown;
    try {
      payload = JSON.parse(text);
    } catch (err: unknown) {
      setParseError(
        t('auth_files.codex_import_parse_error', {
          defaultValue: 'Invalid JSON: {{message}}',
          message: err instanceof Error ? err.message : String(err),
        })
      );
      return;
    }

    setSubmitting(true);
    setParseError('');
    try {
      const response = await authFilesApi.import9RouterCodex(payload);
      setResult(response);
      if (response.imported > 0) {
        onImported();
      }
    } catch (err: unknown) {
      setParseError(
        err instanceof Error
          ? err.message
          : t('auth_files.codex_import_failed', { defaultValue: 'Import failed.' })
      );
    } finally {
      setSubmitting(false);
    }
  };

  const handleClose = () => {
    if (submitting) return;
    onClose();
  };

  const statusText = result
    ? t('auth_files.codex_import_summary', {
        defaultValue: 'Imported {{imported}}, failed {{failed}}, total {{total}}',
        imported: result.imported,
        failed: result.failed,
        total: result.total,
      })
    : '';

  return (
    <Modal
      open={open}
      onClose={handleClose}
      closeDisabled={submitting}
      width={760}
      title={
        <span className={styles.title}>
          <IconFileText size={18} />
          {t('auth_files.codex_import_title', { defaultValue: 'Import Codex JSON (9Router)' })}
        </span>
      }
      footer={
        <>
          <Button variant="secondary" onClick={handleClose} disabled={submitting}>
            {t('common.close')}
          </Button>
          <Button onClick={() => void handleSubmit()} loading={submitting} disabled={!jsonText.trim()}>
            {t('auth_files.codex_import_action', { defaultValue: 'Import accounts' })}
          </Button>
        </>
      }
    >
      <div className={styles.body}>
        <p className={styles.hint}>
          {t('auth_files.codex_import_hint', {
            defaultValue:
              'Accepts 9Router bulk Codex JSON: an array of accounts, a single account, {accounts:[...]}, or a 9Router database backup with providerConnections. Each account becomes a Codex auth file.',
          })}
        </p>

        <div className={styles.fileRow}>
          <input
            ref={fileInputRef}
            type="file"
            accept=".json,application/json"
            className={styles.fileInput}
            onChange={(event) => void handleFileChange(event)}
          />
          <Button variant="secondary" size="sm" onClick={handleChooseFile} disabled={submitting}>
            <IconUpload size={14} />
            {t('auth_files.codex_import_choose_file', { defaultValue: 'Choose JSON file' })}
          </Button>
          {fileName && <span className={styles.fileName}>{fileName}</span>}
        </div>

        <label className={styles.label} htmlFor="codex-9router-json">
          {t('auth_files.codex_import_json_label', { defaultValue: 'Codex JSON' })}
        </label>
        <textarea
          id="codex-9router-json"
          className={styles.textarea}
          value={jsonText}
          onChange={(event) => {
            setJsonText(event.target.value);
            setParseError('');
            setResult(null);
          }}
          placeholder={PLACEHOLDER}
          spellCheck={false}
          disabled={submitting}
        />

        {parseError && (
          <div className={styles.error} role="alert">
            {parseError}
          </div>
        )}

        {result && (
          <div className={styles.result}>
            <div className={styles.resultHeader}>
              <span
                className={
                  result.status === 'ok'
                    ? styles.resultOk
                    : result.status === 'partial'
                      ? styles.resultPartial
                      : styles.resultError
                }
              >
                {statusText}
              </span>
            </div>
            <ul className={styles.resultList}>
              {result.results.map((entry) => (
                <li
                  key={entry.index}
                  className={entry.ok ? styles.resultItemOk : styles.resultItemError}
                >
                  <span className={styles.resultIndex}>#{entry.index + 1}</span>
                  <span className={styles.resultMain}>
                    {entry.ok
                      ? [entry.email, entry.plan_type].filter(Boolean).join(' · ') ||
                        entry.file_name ||
                        t('auth_files.codex_import_entry_ok', { defaultValue: 'Imported' })
                      : entry.error ||
                        t('auth_files.codex_import_entry_failed', { defaultValue: 'Failed' })}
                  </span>
                  {entry.ok && entry.file_name && (
                    <span className={styles.resultFile}>{entry.file_name}</span>
                  )}
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </Modal>
  );
}
