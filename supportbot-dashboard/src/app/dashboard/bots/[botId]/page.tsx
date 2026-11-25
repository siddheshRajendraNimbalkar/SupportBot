import BotDetailClientPage from "./client-page";

export const instant = false;

export default function BotDetailPage({ params }: { params: Promise<{ botId: string }> }) {
  return <BotDetailClientPage params={params} />;
}
