"use client";

import { useState } from "react";

import { cn } from "@/lib/utils";

export function CodeBlock({
  code,
  language,
  className,
}: {
  code: string;
  language?: string;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    await navigator.clipboard.writeText(code);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div
      className={cn(
        "relative rounded-md border border-neutral-200 bg-brand-dark text-white",
        className,
      )}
    >
      {language && (
        <div className="border-b border-white/10 px-3u py-2 text-label uppercase tracking-[0.08em] text-neutral-500">
          {language}
        </div>
      )}
      <pre className="overflow-x-auto px-3u py-3u font-mono text-code">
        <code>{code}</code>
      </pre>
      <button
        onClick={copy}
        className="absolute right-2 top-2 rounded bg-white/10 px-2 py-1 text-label text-white hover:bg-white/20"
        aria-label="Copy code"
      >
        {copied ? "Copied" : "Copy"}
      </button>
    </div>
  );
}
