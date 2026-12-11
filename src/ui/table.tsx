import type {
  HTMLAttributes,
  PropsWithChildren,
  ReactNode,
  TableHTMLAttributes,
  TdHTMLAttributes,
  ThHTMLAttributes,
} from 'react';

interface TableProps extends TableHTMLAttributes<HTMLTableElement> {
  className?: string;
  cols?: ReactNode;
}

export function Table({ children, cols, className, ...rest }: PropsWithChildren<TableProps>) {
  return (
    <div className="overflow-hidden rounded-lg border border-border">
      <div className="overflow-x-auto">
        <table className={`w-full border-collapse text-left text-[13px] ${className ?? ''}`} {...rest}>
          {cols ? <colgroup>{cols}</colgroup> : null}
          {children}
        </table>
      </div>
    </div>
  );
}

export function TableHeader({
  children,
  className,
  ...rest
}: PropsWithChildren<HTMLAttributes<HTMLTableSectionElement>>) {
  return (
    <thead className={`bg-hover/50 text-xs uppercase tracking-wide text-muted ${className ?? ''}`} {...rest}>
      {children}
    </thead>
  );
}

export function TableBody({
  children,
  className,
  ...rest
}: PropsWithChildren<HTMLAttributes<HTMLTableSectionElement>>) {
  return (
    <tbody className={`divide-y divide-border ${className ?? ''}`} {...rest}>
      {children}
    </tbody>
  );
}

interface TableRowProps extends HTMLAttributes<HTMLTableRowElement> {
  selected?: boolean;
}

export function TableRow({ children, className, selected, ...rest }: PropsWithChildren<TableRowProps>) {
  return (
    <tr
      className={`transition-colors hover:bg-hover/50 ${selected ? 'bg-hover' : ''} ${className ?? ''}`}
      {...rest}
    >
      {children}
    </tr>
  );
}

interface TableHeadProps extends ThHTMLAttributes<HTMLTableCellElement> {
  alignRight?: boolean;
}

export function TableHead({ children, className, alignRight, ...rest }: PropsWithChildren<TableHeadProps>) {
  return (
    <th
      className={`px-3 py-2 font-medium ${alignRight ? 'text-right' : ''} ${className ?? ''}`}
      {...rest}
    >
      {children}
    </th>
  );
}

interface TableCellProps extends TdHTMLAttributes<HTMLTableCellElement> {
  alignRight?: boolean;
}

export function TableCell({ children, className, alignRight, ...rest }: PropsWithChildren<TableCellProps>) {
  return (
    <td className={`px-3 py-2 align-middle ${alignRight ? 'text-right' : ''} ${className ?? ''}`} {...rest}>
      {children}
    </td>
  );
}
