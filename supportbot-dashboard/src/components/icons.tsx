type IconProps = { size?: number };

export function Logo({ size = 34 }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 40 40" fill="none" aria-hidden="true">
      <circle cx="20" cy="20" r="20" fill="currentColor" className="logo-disc" />
      <path d="M11 17.5c0-3 2.4-5.5 5.5-5.5h7c3 0 5.5 2.5 5.5 5.5v3c0 3-2.5 5.5-5.5 5.5H20l-5 4v-4.2c-2.3-.7-4-2.8-4-5.3v-3Z" fill="var(--logo-fg, var(--paper))" />
      <circle cx="17" cy="19" r="1.5" fill="currentColor" />
      <circle cx="23" cy="19" r="1.5" fill="currentColor" />
    </svg>
  );
}

export function Arrow({ size = 18 }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M4 10h12M11 5l5 5-5 5" />
    </svg>
  );
}

export function ArrowLeft({ size = 18 }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M16 10H4M9 5l-5 5 5 5" />
    </svg>
  );
}

export function Plus({ size = 18 }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
      <path d="M10 4v12M4 10h12" />
    </svg>
  );
}

export function Close({ size = 22 }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
      <path d="M4 4l12 12M16 4 4 16" />
    </svg>
  );
}

export function Upload({ size = 28 }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M12 16V5M7 9.5 12 4.5l5 5M5 19h14" />
    </svg>
  );
}

export function Spark({ size = 28 }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <path d="M12 0c.9 6.6 5.4 11.1 12 12-6.6.9-11.1 5.4-12 12-.9-6.6-5.4-11.1-12-12C6.6 11.1 11.1 6.6 12 0Z" />
    </svg>
  );
}

export function PagesArt() {
  return (
    <svg className="tile-art" viewBox="0 0 320 300" fill="none" aria-hidden="true">
      <rect x="86" y="18" width="190" height="244" rx="18" fill="#fff" fillOpacity=".16" transform="rotate(8 181 140)" />
      <rect x="54" y="30" width="190" height="244" rx="18" fill="#fff" fillOpacity=".3" transform="rotate(-6 149 152)" />
      <rect x="64" y="22" width="190" height="244" rx="18" fill="#fff" />
      <rect x="90" y="56" width="96" height="12" rx="6" fill="#0d0f2e" />
      <rect x="90" y="86" width="136" height="8" rx="4" fill="#0d0f2e" fillOpacity=".25" />
      <rect x="90" y="104" width="120" height="8" rx="4" fill="#86f2c5" />
      <rect x="90" y="122" width="132" height="8" rx="4" fill="#86f2c5" />
      <rect x="90" y="140" width="100" height="8" rx="4" fill="#0d0f2e" fillOpacity=".25" />
      <rect x="90" y="170" width="136" height="8" rx="4" fill="#0d0f2e" fillOpacity=".25" />
      <rect x="90" y="188" width="84" height="8" rx="4" fill="#ffc6da" />
      <rect x="90" y="206" width="124" height="8" rx="4" fill="#0d0f2e" fillOpacity=".25" />
    </svg>
  );
}
