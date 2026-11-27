import SettingsClientPage from "./client-page";

// This settings screen loads its data in the browser and uses the bot route
// params client-side, so it is intentionally excluded from instant validation.
export const instant = false;

export default function SettingsPage({ params }: { params: Promise<{ botId: string }> }) {
  return <SettingsClientPage params={params} />;
}
