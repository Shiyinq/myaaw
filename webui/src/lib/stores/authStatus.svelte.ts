import { browser } from '$app/environment';
import { AUTH_STORAGE_KEY } from '$lib/constants';

function clearLegacyAuthStorage() {
	if (!browser) return;
	try {
		localStorage.removeItem(AUTH_STORAGE_KEY);
	} catch {
		// Ignore storage restrictions.
	}
}

clearLegacyAuthStorage();

let authenticated = $state(false);
let ready = $state(false);
let bootError = $state('');

export const isAuthenticated = {
	get value() {
		return authenticated;
	},
	set: (value: boolean) => {
		authenticated = value;
		clearLegacyAuthStorage();
	}
};

export const authStatus = {
	get ready() {
		return ready;
	},
	setReady: (value: boolean) => {
		ready = value;
	},
	get bootError() {
		return bootError;
	},
	setBootError: (message: string) => {
		bootError = message;
	}
};
