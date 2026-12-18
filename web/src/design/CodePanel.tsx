

export function CodePanel({ title, children }: { title?: string; children: string }) {
  return (
    <div className="code-panel">
      {title && <div className="label label--on-forest"><span className="label__mark" />{title}</div>}
      <pre>{children}</pre>
    </div>
  );
}
