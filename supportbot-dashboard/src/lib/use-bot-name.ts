"use client";

import { useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { Bot } from "@/lib/types";

/** Looks up a bot's display name so breadcrumbs can show it instead of a generic label. */
export function useBotName(botId: string, token: string | null) {
  const [name, setName] = useState("");
  useEffect(() => {
    if (!token) return;
    let active = true;
    apiRequest<Bot>(`/v1/admin/bots/${botId}`, token)
      .then((bot) => { if (active) setName(bot.name); })
      .catch(() => {});
    return () => { active = false; };
  }, [botId, token]);
  return name;
}
