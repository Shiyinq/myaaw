import { browser } from '$app/environment';
import { ACCESS_TOKEN_KEY, TOKEN_EXPIRES_KEY } from '$lib/constants';
import { isExpired } from '$lib/utils/auth';

function purgeLegacyTokenStorage() {
	if (!browser) return;
	try {
		localStorage.removeItem(ACCESS_TOKEN_KEY);
		localStorage.removeItem(TOKEN_EXPIRES_KEY);
	} catch {
		// Ignore storage restrictions (e.g. private browsing / disabled storage).
	}
}

purgeLegacyTokenStorage();

let token = $state('');
let expiresAt = $state('');

export const accessToken = {
	get value() {
		return token;
	},
	get expiresAt() {
		return expiresAt;
	},
	get isExpired() {
		return !token || isExpired(expiresAt);
	},
	set: (nextToken: string, nextExpiresAt = '') => {
		token = nextToken;
		expiresAt = nextExpiresAt;
		if (!nextToken) {
			purgeLegacyTokenStorage();
		}
	},
	clear: () => {
		token = '';
		expiresAt = '';
		purgeLegacyTokenStorage();
	}
};
