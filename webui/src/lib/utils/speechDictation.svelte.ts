import { browser } from '$app/environment';

interface SpeechEventLike {
	resultIndex: number;
	results: {
		length: number;
		[index: number]: { isFinal: boolean; [index: number]: { transcript: string } };
	};
}

interface RecognitionLike {
	lang: string;
	continuous: boolean;
	interimResults: boolean;
	start: () => void;
	stop: () => void;
	abort: () => void;
	onresult: ((event: SpeechEventLike) => void) | null;
	onerror: ((event: { error?: string }) => void) | null;
	onend: (() => void) | null;
}

export interface SpeechDictationOptions {
	getText: () => string;
	setText: (value: string) => void | Promise<void>;
	getLanguage: () => string;
	onError: (key: string) => void;
}

export interface SpeechDictationController {
	readonly listening: boolean;
	toggle: () => void;
	stop: () => void;
	abort: () => void;
}

/** Resolves the BCP-47 speech recognition language from user preference and UI locale. */
export function resolveDictationLanguage(choice: string, appLocale: string): string {
	const base = choice === 'app' ? appLocale : choice;
	return base === 'id' ? 'id-ID' : 'en-US';
}

function speechConstructor(): (new () => RecognitionLike) | null {
	if (!browser) return null;
	const scope = window as unknown as {
		SpeechRecognition?: new () => RecognitionLike;
		webkitSpeechRecognition?: new () => RecognitionLike;
	};
	return scope.SpeechRecognition ?? scope.webkitSpeechRecognition ?? null;
}

/**
 * Shared Web Speech API dictation controller for chat composers.
 * Must be called during component initialization so cleanup runs on unmount.
 */
export function createSpeechDictation(options: SpeechDictationOptions): SpeechDictationController {
	let listening = $state(false);
	let speech: RecognitionLike | null = null;
	let head = '';
	let settled = '';

	function stop() {
		if (!listening && !speech) return;
		listening = false;
		try {
			speech?.stop();
		} catch {
			// Already stopped.
		}
		speech = null;
	}

	function abort() {
		listening = false;
		try {
			speech?.abort();
		} catch {
			// Already stopped.
		}
		speech = null;
	}

	function toggle() {
		if (listening) {
			stop();
			return;
		}
		const Constructor = speechConstructor();
		if (!Constructor) {
			options.onError('myaaw.chat.speech_unsupported');
			return;
		}
		// One recogniser per dictation: it cannot be started again after an abort.
		const recognition = new Constructor();
		recognition.lang = options.getLanguage();
		recognition.continuous = true;
		recognition.interimResults = true;
		const existing = options.getText();
		head = existing ? `${existing.trimEnd()} ` : '';
		settled = '';
		recognition.onresult = (event) => {
			let interim = '';
			for (let index = event.resultIndex; index < event.results.length; index += 1) {
				const result = event.results[index];
				const text = result[0]?.transcript ?? '';
				if (result.isFinal) settled += text;
				else interim += text;
			}
			void options.setText(`${head}${settled}${interim}`);
		};
		recognition.onerror = (event) => {
			listening = false;
			speech = null;
			const key =
				event.error === 'not-allowed' || event.error === 'service-not-allowed'
					? 'speech_denied'
					: event.error === 'audio-capture'
						? 'speech_no_microphone'
						: 'speech_error';
			options.onError(`myaaw.chat.${key}`);
		};
		recognition.onend = () => {
			if (!listening) return;
			// Chrome ends a session after a pause; keep the dictation going.
			try {
				recognition.start();
			} catch {
				listening = false;
				speech = null;
			}
		};
		try {
			recognition.start();
		} catch {
			options.onError('myaaw.chat.speech_error');
			return;
		}
		speech = recognition;
		listening = true;
	}

	$effect(() => () => abort());

	return {
		get listening() {
			return listening;
		},
		toggle,
		stop,
		abort
	};
}
