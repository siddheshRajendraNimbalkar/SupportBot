import Link from "next/link";
import { Logo } from "@/components/icons";
import { SignalField } from "@/components/signal-field";

const HEADLINE = ["Support that", "reads your", "docs."];

export function AuthShell({ children }: { children: React.ReactNode }) {
  return (
    <main className="auth">
      <section className="auth-hero">
        <SignalField />
        <Link href="/" className="wordmark" aria-label="SupportBot home">
          <Logo /> supportbot
        </Link>
        <div>
          <h1 className="auth-title" aria-label={HEADLINE.join(" ")}>
            {HEADLINE.map((line, i) => (
              <span className="line" key={line} aria-hidden="true">
                <span style={{ ["--i" as string]: i }}>{line}</span>
              </span>
            ))}
          </h1>
          <p className="auth-lede">
            Upload your manuals and policies. Your bot answers customers from them, and says so when it doesn’t know.
          </p>
        </div>
        <ol className="auth-steps">
          <li>Upload documents</li>
          <li>Set the persona</li>
          <li>Embed with an API key</li>
        </ol>
      </section>
      <section className="auth-panel">{children}</section>
    </main>
  );
}
