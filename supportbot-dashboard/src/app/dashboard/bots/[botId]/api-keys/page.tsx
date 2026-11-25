import APIKeysClientPage from "./client-page";

export const instant = false;

export default function APIKeysPage({ params }: { params: Promise<{ botId: string }> }) {
  return <APIKeysClientPage params={params} />;
}
