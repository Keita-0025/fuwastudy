import {
  type AudioPreferences,
  DEFAULT_AUDIO_PREFERENCES,
  parseAudioPreferences,
  serializeAudioPreferences,
} from '../domain/audioVoice';

const AUDIO_PREFS_STORAGE_KEY = 'fuwastudy_audio_prefs_v1';

const listeners = new Set<(prefs: AudioPreferences) => void>();

export function loadAudioPreferences(): AudioPreferences {
  if (typeof localStorage === 'undefined') {
    return { ...DEFAULT_AUDIO_PREFERENCES };
  }
  try {
    return parseAudioPreferences(localStorage.getItem(AUDIO_PREFS_STORAGE_KEY));
  } catch {
    return { ...DEFAULT_AUDIO_PREFERENCES };
  }
}

export function saveAudioPreferences(prefs: AudioPreferences): AudioPreferences {
  const normalized = parseAudioPreferences(serializeAudioPreferences(prefs));
  if (typeof localStorage !== 'undefined') {
    try {
      localStorage.setItem(AUDIO_PREFS_STORAGE_KEY, serializeAudioPreferences(normalized));
    } catch {
      // Safari Private Mode or storage quota errors must not crash audio controls.
    }
  }
  for (const listener of listeners) {
    listener(normalized);
  }
  return normalized;
}

export function updateAudioPreferences(patch: Partial<AudioPreferences>): AudioPreferences {
  const current = loadAudioPreferences();
  return saveAudioPreferences({ ...current, ...patch });
}

export function subscribeAudioPreferences(listener: (prefs: AudioPreferences) => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
