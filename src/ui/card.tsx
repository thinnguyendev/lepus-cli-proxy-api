import type { HTMLAttributes, PropsWithChildren, ReactNode } from 'react';

interface LegacyCardProps extends Omit<HTMLAttributes<HTMLDivElement>, 'title'> {
  title?: ReactNode;
  extra?: ReactNode;
}

/** Card. Supports both the compound API and the legacy `title`/`extra` props. */
export function Card({ title, extra, children, className = '', ...rest }: PropsWithChildren<LegacyCardProps>) {
  if (title || extra) {
    return (
      <section className={`rounded-xl border border-border bg-surface ${className}`} {...rest}>
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4">
          <h2 className="text-[15px] font-semibold leading-6">{title}</h2>
          {extra && <div className="flex shrink-0 items-center gap-2">{extra}</div>}
        </header>
        <div className="px-5 py-4">{children}</div>
      </section>
    );
  }
  return (
    <section className={`rounded-xl border border-border bg-surface ${className}`} {...rest}>
      {children}
    </section>
  );
}

export function CardHeader({ title, description, actions }: { title: ReactNode; description?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-3 border-b border-border px-5 py-4">
      <div className="min-w-0">
        <h2 className="text-[15px] font-semibold leading-6">{title}</h2>
        {description && <p className="mt-0.5 text-[13px] text-muted">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
    </header>
  );
}

export function CardBody({ className = '', ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={`px-5 py-4 ${className}`} {...rest} />;
}

export function CardFooter({ className = '', ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={`border-t border-border px-5 py-3 ${className}`} {...rest} />;
}
