"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { API_BASE_URL, ApiError, apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Bot } from "@/lib/types";
import { ArrowLeft, Arrow } from "@/components/icons";
import { StatusPill } from "@/components/ui";

interface Source {
  document: string;
  page?: number | null;
}

interface ChatMessage {
  role: "user" | "assistant";
  content: string;
  sources?: Source[];
  replyType?: string;
  durationMs?: number;
}

function createSessionId() {
  return `demo-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

async function readVoiceResponse<T>(response: Response, feature: string): Promise<T> {
  const body = await response.text();
  let data: T;
  try {
    data = JSON.parse(body) as T;
  } catch {
    if (response.status === 404) {
      throw new Error(`The ${feature} endpoint was not found. Restart the backend so it loads the voice routes.`);
    }
    throw new Error(`The ${feature} service returned an invalid response (HTTP ${response.status}).`);
  }
  if (!response.ok) {
    const payload = data as { error?: { message?: string } };
    throw new Error(payload.error?.message || `${feature} failed (HTTP ${response.status}).`);
  }
  return data;
}

export default function DemoPage() {
  const { token } = useAuth();
  const [bots, setBots] = useState<Bot[]>([]);
  const [botId, setBotId] = useState("");
  const [sessionId, setSessionId] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [recording, setRecording] = useState(false);
  const [voiceCapturing, setVoiceCapturing] = useState(false);
  const [recordingSeconds, setRecordingSeconds] = useState(0);
  const [voiceBusy, setVoiceBusy] = useState(false);
  const [speakingIndex, setSpeakingIndex] = useState<number | null>(null);
  const [audioReplies, setAudioReplies] = useState(false);
  const [voiceModeOpen, setVoiceModeOpen] = useState(false);
  const [voicePaused, setVoicePaused] = useState(false);
  const [voiceModeStage, setVoiceModeStage] = useState<"listening" | "thinking" | "speaking" | "ready">("ready");
  const bottomRef = useRef<HTMLDivElement>(null);
  const messageInputRef = useRef<HTMLTextAreaElement>(null);
  const recorderRef = useRef<MediaRecorder | null>(null);
  const audioChunksRef = useRef<Blob[]>([]);
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const recordingSecondsRef = useRef(0);
  const voiceModeRef = useRef(false);
  const discardRecordingRef = useRef(false);
  const voicePausedRef = useRef(false);
  const vadTimerRef = useRef<number | null>(null);
  const audioContextRef = useRef<AudioContext | null>(null);
  const startingRecordingRef = useRef(false);
  const resumeTimerRef = useRef<number | null>(null);
  const speechRequestAbortRef = useRef<AbortController | null>(null);
  const voiceSessionStreamRef = useRef<MediaStream | null>(null);
  const voiceSessionRecorderRef = useRef<MediaRecorder | null>(null);
  const voiceSessionVADRef = useRef<number | null>(null);
  const voiceUtteranceTimerRef = useRef<number | null>(null);
  const discardVoiceSegmentRef = useRef(false);
  const voiceAssistantAudioRef = useRef(false);
  const voiceWorkInFlightRef = useRef(false);
  const voiceWorkQueueRef = useRef<Promise<void>>(Promise.resolve());
  const voiceSessionStartingRef = useRef(false);
  const voiceSessionVersionRef = useRef(0);

  useEffect(() => {
    if (!recording) return;
    const timer = window.setInterval(() => {
      const seconds = recordingSecondsRef.current + 1;
      recordingSecondsRef.current = seconds;
      setRecordingSeconds(seconds);
      if (seconds >= 25) {
        recorderRef.current?.stop();
        setRecording(false);
      }
    }, 1000);
    return () => window.clearInterval(timer);
  }, [recording]);

  async function startRecording() {
    if (startingRecordingRef.current || recorderRef.current?.state === "recording") return;
    if (!apiKey || !botId || !navigator.mediaDevices?.getUserMedia) {
      setError("Microphone access requires a secure browser context and an API key.");
      if (voiceModeRef.current) setVoiceModeStage("ready");
      return;
    }
    startingRecordingRef.current = true;
    let stream: MediaStream | undefined;
    try {
      const microphoneStream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
      stream = microphoneStream;
      const recorder = new MediaRecorder(microphoneStream);
      recorderRef.current = recorder;
      audioChunksRef.current = [];
      if (voiceModeRef.current) {
        const audioContext = new AudioContext();
        const analyser = audioContext.createAnalyser();
        analyser.fftSize = 512;
        audioContext.createMediaStreamSource(microphoneStream).connect(analyser);
        audioContextRef.current = audioContext;
        void audioContext.resume();
        const samples = new Uint8Array(analyser.fftSize);
        let speechDetected = false;
        let lastSpeechAt = 0;
        vadTimerRef.current = window.setInterval(() => {
          if (recorder.state !== "recording") return;
          analyser.getByteTimeDomainData(samples);
          let energy = 0;
          for (const sample of samples) {
            const normalized = (sample - 128) / 128;
            energy += normalized * normalized;
          }
          const volume = Math.sqrt(energy / samples.length);
          const now = Date.now();
          if (volume > 0.025) {
            speechDetected = true;
            lastSpeechAt = now;
          } else if (speechDetected && now - lastSpeechAt > 1600) {
            if (vadTimerRef.current !== null) window.clearInterval(vadTimerRef.current);
            vadTimerRef.current = null;
            recorder.stop();
            setRecording(false);
          }
        }, 100);
      }
      recorder.ondataavailable = (event) => { if (event.data.size) audioChunksRef.current.push(event.data); };
      recorder.onstop = async () => {
        if (vadTimerRef.current !== null) window.clearInterval(vadTimerRef.current);
        vadTimerRef.current = null;
        if (audioContextRef.current) {
          void audioContextRef.current.close();
          audioContextRef.current = null;
        }
        microphoneStream.getTracks().forEach((track) => track.stop());
        setRecording(false);
        if (discardRecordingRef.current) {
          discardRecordingRef.current = false;
          return;
        }
        const audio = new Blob(audioChunksRef.current, { type: recorder.mimeType || "audio/webm" });
        if (!audio.size) {
          if (voiceModeRef.current) resumeVoiceListening();
          return;
        }
        const form = new FormData();
        form.append("file", audio, "microphone.webm");
        setVoiceBusy(true);
        const voiceConversation = voiceModeRef.current;
        if (voiceConversation) setVoiceModeStage("thinking");
        setError("");
        try {
          const res = await fetch(`${API_BASE_URL}/v1/bots/${botId}/voice/transcribe`, {
            method: "POST", headers: { "X-API-Key": apiKey }, body: form,
          });
          const data = await readVoiceResponse<{ transcript?: string }>(res, "Speech recognition");
          if (!data.transcript) throw new Error("No speech was detected. Try recording again.");
          if (voiceConversation) {
            if (!voiceModeRef.current) return;
            const reply = await send(data.transcript.trim());
            if (reply && voiceModeRef.current) {
              setVoiceModeStage("speaking");
              await speak(reply, -1, true);
              if (voiceModeRef.current && !voicePausedRef.current) resumeVoiceListening();
            } else if (voiceModeRef.current && !voicePausedRef.current) resumeVoiceListening();
          } else {
            setInput((current) => [current.trim(), data.transcript?.trim()].filter(Boolean).join(" "));
          }
        } catch (err) {
          setError(err instanceof Error ? err.message : "Speech recognition failed.");
          if (voiceModeRef.current && !voicePausedRef.current) resumeVoiceListening();
        } finally { setVoiceBusy(false); }
      };
      recorder.start();
      startingRecordingRef.current = false;
      recordingSecondsRef.current = 0;
      setRecordingSeconds(0);
      setRecording(true);
      if (voiceModeRef.current) setVoiceModeStage("listening");
      setError("");
    } catch {
      startingRecordingRef.current = false;
      stream?.getTracks().forEach((track) => track.stop());
      setError("Microphone permission was denied or no microphone is available.");
      if (voiceModeRef.current) setVoiceModeStage("ready");
    }
  }

  async function toggleRecording() {
    if (recording) {
      recorderRef.current?.stop();
      setRecording(false);
      return;
    }
    await startRecording();
  }

  function resumeVoiceListening() {
    if (startingRecordingRef.current || recorderRef.current?.state === "recording") return;
    setVoiceModeStage("ready");
    if (resumeTimerRef.current !== null) window.clearTimeout(resumeTimerRef.current);
    resumeTimerRef.current = window.setTimeout(() => {
      resumeTimerRef.current = null;
      if (voiceModeRef.current && !voicePausedRef.current) void startRecording();
    }, 450);
  }

  async function startVoiceSession() {
    if (!voiceModeRef.current || voicePausedRef.current || voiceSessionStartingRef.current || voiceSessionStreamRef.current) return;
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
      setError("This browser does not support live voice mode. Try a recent version of Chrome or Edge.");
      voicePausedRef.current = true;
      setVoicePaused(true);
      setVoiceModeStage("ready");
      return;
    }
    voiceSessionStartingRef.current = true;
    let microphoneStream: MediaStream | null = null;
    try {
      const stream = microphoneStream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
      if (!voiceModeRef.current || voicePausedRef.current) {
        stream.getTracks().forEach((track) => track.stop());
        return;
      }
      const context = new AudioContext();
      const analyser = context.createAnalyser();
      analyser.fftSize = 512;
      context.createMediaStreamSource(stream).connect(analyser);
      void context.resume();
      voiceSessionStreamRef.current = stream;
      audioContextRef.current = context;
      const samples = new Uint8Array(analyser.fftSize);
      let speechActive = false;
      let lastSpeechAt = 0;
      let speechBeganAt = 0;
      const sessionVersion = voiceSessionVersionRef.current;

      const beginUtterance = () => {
        if (voiceSessionRecorderRef.current?.state === "recording") return;
        if (voiceWorkInFlightRef.current && !voiceAssistantAudioRef.current) return;
        const recorder = new MediaRecorder(stream);
        const chunks: Blob[] = [];
        voiceSessionRecorderRef.current = recorder;
        recorder.ondataavailable = (event) => { if (event.data.size) chunks.push(event.data); };
        recorder.onstop = () => {
          if (voiceUtteranceTimerRef.current !== null) window.clearTimeout(voiceUtteranceTimerRef.current);
          voiceUtteranceTimerRef.current = null;
          if (voiceSessionRecorderRef.current === recorder) voiceSessionRecorderRef.current = null;
          speechActive = false;
          lastSpeechAt = 0;
          setVoiceCapturing(false);
          if (discardVoiceSegmentRef.current) {
            discardVoiceSegmentRef.current = false;
            return;
          }
          const audio = new Blob(chunks, { type: recorder.mimeType || "audio/webm" });
          if (audio.size > 0 && voiceModeRef.current && !voicePausedRef.current) queueVoiceTurn(audio, sessionVersion);
        };
        recorder.start();
        setVoiceCapturing(true);
        setVoiceModeStage("listening");
        voiceUtteranceTimerRef.current = window.setTimeout(() => {
          if (recorder.state === "recording") recorder.stop();
        }, 25_000);
      };

      voiceSessionVADRef.current = window.setInterval(() => {
        if (!voiceModeRef.current || voicePausedRef.current) return;
        analyser.getByteTimeDomainData(samples);
        let energy = 0;
        for (const sample of samples) {
          const normalized = (sample - 128) / 128;
          energy += normalized * normalized;
        }
        const volume = Math.sqrt(energy / samples.length);
        const now = Date.now();
        if (volume > 0.025) {
          if (!speechActive) {
            speechActive = true;
            speechBeganAt = now;
            beginUtterance();
          }
          lastSpeechAt = now;
          if (voiceAssistantAudioRef.current && now - speechBeganAt > 220) interruptAssistant();
        } else if (speechActive && now - lastSpeechAt > 1600) {
          speechActive = false;
          if (voiceSessionRecorderRef.current?.state === "recording") voiceSessionRecorderRef.current.stop();
        }
      }, 100);
      setVoiceModeStage("listening");
      setError("");
    } catch {
      microphoneStream?.getTracks().forEach((track) => track.stop());
      voicePausedRef.current = true;
      setVoicePaused(true);
      setError("Microphone permission was denied or no microphone is available.");
      setVoiceModeStage("ready");
    } finally {
      voiceSessionStartingRef.current = false;
    }
  }

  function stopVoiceSessionMic(discardCurrent = true) {
    if (voiceSessionVADRef.current !== null) window.clearInterval(voiceSessionVADRef.current);
    voiceSessionVADRef.current = null;
    if (voiceUtteranceTimerRef.current !== null) window.clearTimeout(voiceUtteranceTimerRef.current);
    voiceUtteranceTimerRef.current = null;
    const recorder = voiceSessionRecorderRef.current;
    if (recorder?.state === "recording") {
      discardVoiceSegmentRef.current = discardCurrent;
      recorder.stop();
    }
    voiceSessionRecorderRef.current = null;
    voiceSessionStreamRef.current?.getTracks().forEach((track) => track.stop());
    voiceSessionStreamRef.current = null;
    if (audioContextRef.current) {
      void audioContextRef.current.close();
      audioContextRef.current = null;
    }
    setVoiceCapturing(false);
  }

  function interruptAssistant() {
    if (!voiceAssistantAudioRef.current && speakingIndex !== -1) return;
    voiceAssistantAudioRef.current = false;
    speechRequestAbortRef.current?.abort();
    speechRequestAbortRef.current = null;
    audioRef.current?.pause();
    audioRef.current = null;
    setSpeakingIndex(null);
    setVoiceModeStage("listening");
  }

  function queueVoiceTurn(audio: Blob, sessionVersion: number) {
    const processTurn = async () => {
      if (!voiceModeRef.current || voicePausedRef.current || sessionVersion !== voiceSessionVersionRef.current) return;
      voiceWorkInFlightRef.current = true;
      setVoiceBusy(true);
      setVoiceModeStage("thinking");
      try {
        const form = new FormData();
        const extension = audio.type.includes("mp4") ? "mp4" : "webm";
        form.append("file", audio, `microphone.${extension}`);
        const transcription = await fetch(`${API_BASE_URL}/v1/bots/${botId}/voice/transcribe`, {
          method: "POST", headers: { "X-API-Key": apiKey }, body: form,
        });
        const data = await readVoiceResponse<{ transcript?: string }>(transcription, "Speech recognition");
        if (!data.transcript?.trim() || !voiceModeRef.current || sessionVersion !== voiceSessionVersionRef.current) return;
        const reply = await send(data.transcript.trim());
        if (reply && voiceModeRef.current && sessionVersion === voiceSessionVersionRef.current) {
          setVoiceModeStage("speaking");
          voiceAssistantAudioRef.current = true;
          await speak(reply, -1, true);
          voiceAssistantAudioRef.current = false;
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : "Voice conversation failed.");
      } finally {
        voiceAssistantAudioRef.current = false;
        voiceWorkInFlightRef.current = false;
        setVoiceBusy(false);
        if (voiceModeRef.current && !voicePausedRef.current && sessionVersion === voiceSessionVersionRef.current) setVoiceModeStage("listening");
      }
    };
    voiceWorkQueueRef.current = voiceWorkQueueRef.current.then(processTurn, processTurn);
  }

  async function speak(text: string, index: number, waitForEnd = false) {
    if (!apiKey) return;
    if (speakingIndex === index) {
      speechRequestAbortRef.current?.abort();
      speechRequestAbortRef.current = null;
      audioRef.current?.pause();
      audioRef.current = null;
      setSpeakingIndex(null);
      return;
    }
    speechRequestAbortRef.current?.abort();
    const controller = new AbortController();
    speechRequestAbortRef.current = controller;
    setSpeakingIndex(index);
    setError("");
    try {
      const res = await fetch(`${API_BASE_URL}/v1/bots/${botId}/voice/speak`, {
        method: "POST", headers: { "Content-Type": "application/json", "X-API-Key": apiKey },
        body: JSON.stringify({ text, language_code: "en-IN" }),
        signal: controller.signal,
      });
      if (controller.signal.aborted) return;
      speechRequestAbortRef.current = null;
      const data = await readVoiceResponse<{ audio?: string }>(res, "Speech synthesis");
      if (!data.audio) throw new Error("Speech synthesis returned no audio.");
      audioRef.current?.pause();
      const audio = new Audio(`data:audio/wav;base64,${data.audio}`);
      audioRef.current = audio;
      if (waitForEnd) {
        await new Promise<void>((resolve, reject) => {
          audio.onended = () => { setSpeakingIndex(null); resolve(); };
          audio.onpause = () => { setSpeakingIndex(null); resolve(); };
          audio.onerror = () => { setError("Could not play the generated speech. Try again."); setSpeakingIndex(null); reject(new Error("Audio playback failed.")); };
          void audio.play().catch(reject);
        });
      } else {
        audio.onended = () => setSpeakingIndex(null);
        audio.onerror = () => { setError("Could not play the generated speech. Try again."); setSpeakingIndex(null); };
        await audio.play();
      }
    } catch (err) {
      if (!(err instanceof DOMException && err.name === "AbortError")) setError(err instanceof Error ? err.message : "Speech synthesis failed.");
      if (speechRequestAbortRef.current === controller) speechRequestAbortRef.current = null;
      setSpeakingIndex(null);
    }
  }

  useEffect(() => {
    setSessionId(createSessionId());
  }, []);

  function startNewSession() {
    speechRequestAbortRef.current?.abort();
    speechRequestAbortRef.current = null;
    audioRef.current?.pause();
    audioRef.current = null;
    setSpeakingIndex(null);
    setSessionId(createSessionId());
    setMessages([]);
    setInput("");
    setError("");
  }

  function openVoiceMode() {
    if (!apiKey || !botId) {
      setError("Choose a bot and add its API key in settings to start voice mode.");
      return;
    }
    voiceModeRef.current = true;
    voiceSessionVersionRef.current += 1;
    voicePausedRef.current = false;
    voiceAssistantAudioRef.current = false;
    setVoicePaused(false);
    setVoiceModeOpen(true);
    setError("");
    setVoiceModeStage("listening");
    void startVoiceSession();
  }

  function closeVoiceMode() {
    voiceModeRef.current = false;
    voiceSessionVersionRef.current += 1;
    voicePausedRef.current = true;
    setVoicePaused(true);
    setVoiceModeOpen(false);
    setVoiceModeStage("ready");
    speechRequestAbortRef.current?.abort();
    speechRequestAbortRef.current = null;
    if (resumeTimerRef.current !== null) window.clearTimeout(resumeTimerRef.current);
    resumeTimerRef.current = null;
    stopVoiceSessionMic();
    if (recording) { discardRecordingRef.current = true; recorderRef.current?.stop(); setRecording(false); }
    voiceAssistantAudioRef.current = false;
    audioRef.current?.pause();
    audioRef.current = null;
    setSpeakingIndex(null);
  }

  function toggleVoiceModeMic() {
    if (voiceAssistantAudioRef.current || speakingIndex === -1) {
      interruptAssistant();
      return;
    }
    if (resumeTimerRef.current !== null) window.clearTimeout(resumeTimerRef.current);
    resumeTimerRef.current = null;
    if (!voicePausedRef.current) {
      voicePausedRef.current = true;
      setVoicePaused(true);
      stopVoiceSessionMic();
      setVoiceModeStage("ready");
    } else {
      voicePausedRef.current = false;
      setVoicePaused(false);
      setVoiceModeStage("listening");
      void startVoiceSession();
    }
  }

  useEffect(() => {
    if (!token) return;
    apiRequest<{ bots: Bot[] }>("/v1/admin/bots?limit=50&offset=0", token)
      .then((p) => {
        const list = p.bots ?? [];
        setBots(list);
        if (list.length > 0) setBotId(list[0].id);
      })
      .catch(() => {});
  }, [token]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, loading]);

  async function send(overrideText?: string) {
    const text = (overrideText ?? input).trim();
    if (!text || !botId || !apiKey || loading) return;
    const activeSessionId = sessionId || createSessionId();
    if (!sessionId) setSessionId(activeSessionId);
    setInput("");
    setError("");
    setMessages((prev) => [...prev, { role: "user", content: text }]);
    setLoading(true);
    const t0 = performance.now();
    try {
      const res = await fetch(`${API_BASE_URL}/v1/bots/${botId}/chat`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-API-Key": apiKey },
        body: JSON.stringify({ session_id: activeSessionId, message: text }),
      });
      if (!res.ok) {
        let code = "error";
        try {
          code = ((await res.json()) as { error?: { code?: string } }).error?.code ?? code;
        } catch {}
        if (code === "origin_not_allowed") {
          throw new Error(`This API key does not allow ${window.location.origin}. Add this origin to the key’s Allowed origins on the bot’s API keys page, then try again.`);
        }
        throw new ApiError(res.status, code);
      }
      const durationMs = Math.round(performance.now() - t0);
      const data = (await res.json()) as { reply: string; sources: Source[]; type: string };
      const assistantIndex = messages.length + 1;
      setMessages((prev) => [
        ...prev,
        { role: "assistant", content: data.reply, sources: data.sources ?? [], replyType: data.type, durationMs },
      ]);
      if (audioReplies && !voiceModeRef.current) void speak(data.reply, assistantIndex);
      return data.reply;
    } catch (err) {
      setError(err instanceof Error ? err.message : "Request failed");
      return null;
    } finally {
      setLoading(false);
    }
  }

  const selectedBot = bots.find((b) => b.id === botId);

  return (
    <div className="demo">
      <header className="demo-header">
        <Link className="demo-back" href="/dashboard"><ArrowLeft size={17} /><span>Dashboard</span></Link>
        <div className="demo-header-title">
          <span className="demo-header-mark">S</span>
          <span>SupportBot <small>Playground</small></span>
        </div>
        <div className="demo-header-actions">
          <button className="demo-new-chat" type="button" onClick={startNewSession} disabled={loading} aria-label="Start a new chat">
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
            <span>New chat</span>
          </button>
          <button className="demo-voice-mode-launch" type="button" onClick={openVoiceMode} aria-label="Start voice conversation" title="Start voice conversation">
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M12 3v18M8 7v10M4 10v4M16 7v10M20 10v4" /></svg>
            <span>Voice</span>
          </button>
          <details className="demo-settings">
            <summary aria-label="Chat settings">
              <span>{selectedBot?.name || "Choose a bot"}</span>
              <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true"><path d="m5 7 5 5 5-5" /></svg>
            </summary>
            <div className="demo-settings-panel">
              <label>
                Bot
                <select value={botId} onChange={(e) => { setBotId(e.target.value); setApiKey(""); startNewSession(); }}>
                  {bots.length === 0 && <option value="">No bots found</option>}
                  {bots.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
                </select>
              </label>
              <label>
                Bot API key
                <input type="password" placeholder="Paste a key for this bot" value={apiKey} onChange={(e) => setApiKey(e.target.value)} autoComplete="off" />
              </label>
              {selectedBot && <div className="demo-settings-meta"><StatusPill status={selectedBot.status} />{selectedBot.description && <span>{selectedBot.description}</span>}</div>}
              <p>Each bot key stays in this browser session and is sent only with chat and voice requests.</p>
            </div>
          </details>
        </div>
      </header>

      <main className="demo-main">
        <div className="demo-chat" aria-live="polite">
          <div className={`demo-chat-inner ${messages.length === 0 ? "is-empty" : ""}`}>
            {messages.length === 0 && !loading && (
              <div className="demo-empty">
                <span className="demo-empty-spark">✳</span>
                <h1>What can I help you with?</h1>
                <p>Ask a question and your support assistant will help you find an answer.</p>
                <div className="demo-prompts">
                  {["What can you help me with?", "How do I get started?", "I have a support question"].map((prompt) => (
                    <button type="button" key={prompt} onClick={() => { setInput(prompt); void send(prompt); }} disabled={!apiKey || !botId}>{prompt}<span aria-hidden="true">↗</span></button>
                  ))}
                </div>
              </div>
            )}
            {messages.map((msg, i) => (
              <article key={i} className={`demo-turn ${msg.role}`}>
                {msg.role === "assistant" && <div className="demo-avatar" aria-hidden="true">S</div>}
                <div className="demo-turn-body">
                  <div className={`bubble ${msg.role}`}>{msg.content}</div>
                  {msg.role === "assistant" && (
                    <>
                      <div className="demo-msg-meta">
                        {msg.replyType && <span className={`demo-reply-type demo-reply-type--${msg.replyType}`}>{msg.replyType === "answer" ? "LLM" : msg.replyType}</span>}
                        {msg.durationMs !== undefined && <span className="demo-timer">{msg.durationMs}ms</span>}
                        <button className={`demo-speak ${speakingIndex === i ? "is-speaking" : ""}`} type="button" onClick={() => speak(msg.content, i)} disabled={speakingIndex !== null && speakingIndex !== i} aria-label={speakingIndex === i ? "Stop spoken reply" : "Play reply aloud"}>
                          <span aria-hidden="true">{speakingIndex === i ? "■" : "▶"}</span>{speakingIndex === i ? "Stop" : "Listen"}
                        </button>
                      </div>
                      {msg.sources && msg.sources.length > 0 && <ul className="demo-sources" aria-label="Sources">{msg.sources.map((source, j) => <li key={j}>{source.document}{source.page != null ? ` · p.${source.page}` : ""}</li>)}</ul>}
                    </>
                  )}
                </div>
              </article>
            ))}
            {loading && <article className="demo-turn assistant" role="status" aria-label="Bot is replying"><div className="demo-avatar" aria-hidden="true">S</div><div className="bubble assistant typing"><i /><i /><i /></div></article>}
            <div ref={bottomRef} />
          </div>
        </div>

        <div className="demo-composer-area">
          <div className="demo-composer-wrap">
            {error && <div className="notice error" role="alert">{error}</div>}
            {(recording || voiceBusy) && <div className={`voice-status ${recording ? "is-recording" : "is-processing"}`} role="status" aria-live="polite"><span className="voice-status-dot" /><span>{recording ? "Listening" : "Transcribing your recording"}</span>{recording && <span className="voice-status-time">0:{String(recordingSeconds).padStart(2, "0")} / 0:25</span>}<span className="voice-status-hint">{recording ? "Speak naturally. Stop when you’re done." : "This usually takes a few seconds."}</span></div>}
            <form className="composer" onSubmit={(e) => { e.preventDefault(); send(); }}>
              <textarea
                ref={messageInputRef}
                value={input}
                onChange={(e) => {
                  setInput(e.target.value);
                  e.currentTarget.style.height = "auto";
                  e.currentTarget.style.height = `${Math.min(e.currentTarget.scrollHeight, 160)}px`;
                }}
                onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); send(); } }}
                placeholder={apiKey ? "Message your support assistant" : "Add a bot API key in settings to start"}
                aria-label="Message"
                disabled={!apiKey || !botId || recording || voiceBusy}
                maxLength={1000}
                rows={1}
              />
              <div className="composer-tools">
                <div className="composer-left-tools">
                  <button className={`composer-tool voice-button ${recording ? "recording" : ""}`} type="button" onClick={toggleRecording} disabled={!apiKey || !botId || loading || voiceBusy} aria-label={recording ? "Stop recording and transcribe" : "Record a voice message"} title={recording ? "Stop recording" : "Record voice input"}>
                    <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{recording ? <rect x="6" y="6" width="12" height="12" rx="2" /> : <><rect x="9" y="2" width="6" height="12" rx="3" /><path d="M5 10a7 7 0 0 0 14 0M12 17v5m-4 0h8" /></>}</svg>
                    <span className="voice-button-label">{recording ? "Stop" : "Voice"}</span>
                  </button>
                  <button className={`composer-tool audio-reply-toggle ${audioReplies ? "is-active" : ""}`} type="button" onClick={() => setAudioReplies((enabled) => !enabled)} disabled={!apiKey || !botId} aria-pressed={audioReplies} title={audioReplies ? "Turn off automatic audio replies" : "Turn on automatic audio replies"}>
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M11 5 6 9H3v6h3l5 4zM15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13" /></svg>
                    <span>Audio {audioReplies ? "on" : "off"}</span>
                  </button>
                </div>
                <div className="composer-right-tools">
                  <span className="composer-enter-hint">Enter to send · Shift+Enter for new line</span>
                  <button className="composer-send" type="submit" disabled={!input.trim() || !apiKey || !botId || loading || recording || voiceBusy} aria-label="Send message">
                    {loading ? <span className="composer-send-spinner" /> : <Arrow size={18} />}
                  </button>
                </div>
              </div>
            </form>
            <p className="demo-disclaimer">AI responses may be inaccurate. Check important information with your support team.</p>
          </div>
        </div>
      </main>
      {voiceModeOpen && (
        <section className="voice-mode-overlay" role="dialog" aria-modal="true" aria-labelledby="voice-mode-title">
          <header className="voice-mode-header">
            <div className="voice-mode-brand"><span className="demo-header-mark">S</span><span id="voice-mode-title">SupportBot Voice</span></div>
            <button className="voice-mode-close" type="button" onClick={closeVoiceMode} aria-label="Close voice mode">
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18" /></svg>
            </button>
          </header>
          <div className={`voice-mode-center is-${voiceModeStage}`}>
            <div className="voice-orb" aria-hidden="true"><span /><span /><span /><span /><span /></div>
            <h2>{voiceModeStage === "listening" ? "I’m listening" : voiceModeStage === "thinking" ? "Thinking" : voiceModeStage === "speaking" ? "Speaking" : "Ready when you are"}</h2>
            <p>{voiceModeStage === "listening" ? "Speak naturally. I’ll respond after you finish. You can talk over me anytime." : voiceModeStage === "thinking" ? "Your message is being transcribed and sent to your assistant." : voiceModeStage === "speaking" ? "Your assistant is replying aloud. Speak at any time to interrupt." : error ? "Check the message below, then tap the mic to try again." : voicePaused ? "Microphone paused. Tap the mic to resume." : "Getting the microphone ready…"}</p>
            {voiceModeStage === "ready" && messages.length > 0 && <div className="voice-mode-last-reply">{messages[messages.length - 1].content}</div>}
            {error && <div className="voice-mode-error" role="alert">{error}</div>}
          </div>
          <footer className="voice-mode-controls">
            <button className={`voice-mode-mic ${voiceCapturing ? "is-recording" : ""} ${speakingIndex === -1 ? "is-interrupting" : ""}`} type="button" onClick={toggleVoiceModeMic} disabled={voiceBusy && speakingIndex !== -1 && !voiceCapturing} aria-label={voiceAssistantAudioRef.current || speakingIndex === -1 ? "Interrupt reply and speak" : voicePaused ? "Resume microphone" : "Pause microphone"}>
              {voicePaused ? <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M11 5 6 9H3v6h3l5 4zM15.5 8.5a5 5 0 0 1 0 7" /><path d="m18 9 4 6m0-6-4 6" /></svg> : <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><rect x="9" y="2" width="6" height="12" rx="3" /><path d="M5 10a7 7 0 0 0 14 0M12 17v5m-4 0h8" /></svg>}
            </button>
            <span>{voiceCapturing ? "Microphone on · speak naturally" : speakingIndex === -1 ? "Assistant speaking · talk anytime to interrupt" : voiceBusy ? "Processing your turn…" : voicePaused ? "Tap the mic to resume" : "Listening for your next turn"}</span>
            <small>Your microphone stays active throughout voice mode. Close or mute it anytime.</small>
          </footer>
        </section>
      )}
    </div>
  );
}
