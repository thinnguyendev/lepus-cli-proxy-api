import { useTranslation } from 'react-i18next';
import { ModelAccessPanel } from './components/ModelAccessPanel';
import styles from './ProvidersWorkbenchPage.module.scss';

export function ModelAccessPage() {
  const { t } = useTranslation();
  return (
    <div className={styles.page}>
      <h1>{t('modelAccess.title')}</h1>
      <ModelAccessPanel />
    </div>
  );
}
