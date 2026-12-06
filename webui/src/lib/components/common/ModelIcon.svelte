<script lang="ts">
	import { Cpu } from 'lucide-svelte';
	import { cn } from '$lib/utils';

	interface Props {
		/** Model identifier or display label (takes priority so e.g. OpenCode + Gemini shows Gemini). */
		model?: string;
		/** Provider or group name (used as fallback when the model name has no known family). */
		provider?: string;
		/** External runtime preset (e.g. `codex`, `claude_code`, `opencode`, `antigravity`, `pi`, `omp`, `deepseek_harness`). */
		runtimePreset?: string;
		/** External runtime type (e.g. `acp`, `cli`). */
		runtimeType?: string;
		class?: string;
	}

	let {
		model = '',
		provider = '',
		runtimePreset = '',
		runtimeType = '',
		class: className = 'h-3.5 w-3.5'
	}: Props = $props();

	const uid = $props.id();

	type BrandKey =
		| 'gemini'
		| 'claude'
		| 'openai'
		| 'deepseek'
		| 'grok'
		| 'mistral'
		| 'meta'
		| 'qwen'
		| 'kimi'
		| 'openrouter'
		| 'groq'
		| 'antigravity'
		| 'opencode'
		| 'pi'
		| 'omp'
		| '';

	function detectBrandFromText(raw: string): BrandKey {
		const s = raw.trim().toLowerCase();
		if (!s) return '';
		// Check specific model families & vendor prefixes first.
		if (/\b(gemini|gemma|imagen|veo)\b|google\/|google-/.test(s)) return 'gemini';
		if (/\b(claude|sonnet|opus|haiku|anthropic)\b|anthropic\//.test(s)) return 'claude';
		if (/\b(deepseek)\b|deepseek\//.test(s)) return 'deepseek';
		if (/\b(gpt|chatgpt|codex|o1|o3|o4|davinci|openai)\b|openai\/|gpt-|^o[134](-|$)/.test(s)) {
			return 'openai';
		}
		if (/\b(grok|xai)\b|x-ai\//.test(s)) return 'grok';
		if (/\b(mistral|mixtral|codestral|pixtral|devstral|ministral|magistral)\b|mistralai\//.test(s))
			return 'mistral';
		if (/\b(qwen|qwq|qvq)\b|qwen\//.test(s)) return 'qwen';
		if (/\b(llama|meta-llama)\b|meta-llama\/|meta\//.test(s)) return 'meta';
		if (/\b(kimi|moonshot)\b|moonshotai\//.test(s)) return 'kimi';
		if (/\bopenrouter\b/.test(s)) return 'openrouter';
		if (/\bgroq\b/.test(s)) return 'groq';
		return '';
	}

	function detectBrandFromRuntime(preset: string, type: string): BrandKey {
		const raw = (preset || type).trim().toLowerCase();
		switch (raw) {
			case 'antigravity':
				return 'antigravity';
			case 'claude_code':
				return 'claude';
			case 'codex':
				return 'openai';
			case 'deepseek_harness':
				return 'deepseek';
			case 'opencode':
				return 'opencode';
			case 'pi':
				return 'pi';
			case 'omp':
				return 'omp';
			default:
				return '';
		}
	}

	const brand = $derived.by<BrandKey>(() => {
		return (
			detectBrandFromText(model) ||
			detectBrandFromText(provider) ||
			detectBrandFromRuntime(runtimePreset, runtimeType)
		);
	});
</script>

{#if brand === 'gemini'}
	<!-- Official Google Gemini logo (@lobehub/icons-static-svg, MIT) -->
	<svg viewBox="0 0 24 24" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<path
			d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z"
			fill="#3186FF"
		/>
		<path
			d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z"
			fill="url(#{uid}-gemini-0)"
		/>
		<path
			d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z"
			fill="url(#{uid}-gemini-1)"
		/>
		<path
			d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z"
			fill="url(#{uid}-gemini-2)"
		/>
		<defs>
			<linearGradient
				id="{uid}-gemini-0"
				x1="7"
				x2="11"
				y1="15.5"
				y2="12"
				gradientUnits="userSpaceOnUse"
			>
				<stop stop-color="#08B962" />
				<stop offset="1" stop-color="#08B962" stop-opacity="0" />
			</linearGradient>
			<linearGradient
				id="{uid}-gemini-1"
				x1="8"
				x2="11.5"
				y1="5.5"
				y2="11"
				gradientUnits="userSpaceOnUse"
			>
				<stop stop-color="#F94543" />
				<stop offset="1" stop-color="#F94543" stop-opacity="0" />
			</linearGradient>
			<linearGradient
				id="{uid}-gemini-2"
				x1="3.5"
				x2="17.5"
				y1="13.5"
				y2="12"
				gradientUnits="userSpaceOnUse"
			>
				<stop stop-color="#FABC12" />
				<stop offset=".46" stop-color="#FABC12" stop-opacity="0" />
			</linearGradient>
		</defs>
	</svg>
{:else if brand === 'claude'}
	<!-- Anthropic Claude logo (@lobehub/icons-static-svg, MIT) -->
	<svg viewBox="0 0 24 24" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<path
			d="M4.709 15.955l4.72-2.647.08-.23-.08-.128H9.2l-.79-.048-2.698-.073-2.339-.097-2.266-.122-.571-.121L0 11.784l.055-.352.48-.321.686.06 1.52.103 2.278.158 1.652.097 2.449.255h.389l.055-.157-.134-.098-.103-.097-2.358-1.596-2.552-1.688-1.336-.972-.724-.491-.364-.462-.158-1.008.656-.722.881.06.225.061.893.686 1.908 1.476 2.491 1.833.365.304.145-.103.019-.073-.164-.274-1.355-2.446-1.446-2.49-.644-1.032-.17-.619a2.97 2.97 0 01-.104-.729L6.283.134 6.696 0l.996.134.42.364.62 1.414 1.002 2.229 1.555 3.03.456.898.243.832.091.255h.158V9.01l.128-1.706.237-2.095.23-2.695.08-.76.376-.91.747-.492.584.28.48.685-.067.444-.286 1.851-.559 2.903-.364 1.942h.212l.243-.242.985-1.306 1.652-2.064.73-.82.85-.904.547-.431h1.033l.76 1.129-.34 1.166-1.064 1.347-.881 1.142-1.264 1.7-.79 1.36.073.11.188-.02 2.856-.606 1.543-.28 1.841-.315.833.388.091.395-.328.807-1.969.486-2.309.462-3.439.813-.042.03.049.061 1.549.146.662.036h1.622l3.02.225.79.522.474.638-.079.485-1.215.62-1.64-.389-3.829-.91-1.312-.329h-.182v.11l1.093 1.068 2.006 1.81 2.509 2.33.127.578-.322.455-.34-.049-2.205-1.657-.851-.747-1.926-1.62h-.128v.17l.444.649 2.345 3.521.122 1.08-.17.353-.608.213-.668-.122-1.374-1.925-1.415-2.167-1.143-1.943-.14.08-.674 7.254-.316.37-.729.28-.607-.461-.322-.747.322-1.476.389-1.924.315-1.53.286-1.9.17-.632-.012-.042-.14.018-1.434 1.967-2.18 2.945-1.726 1.845-.414.164-.717-.37.067-.662.401-.589 2.388-3.036 1.44-1.882.93-1.086-.006-.158h-.055L4.132 18.56l-1.13.146-.487-.456.061-.746.231-.243 1.908-1.312-.006.006z"
			fill="#D97757"
			fill-rule="nonzero"
		/>
	</svg>
{:else if brand === 'openai'}
	<!-- OpenAI logo (@lobehub/icons-static-svg, MIT) -->
	<svg
		viewBox="0 0 24 24"
		class={cn('shrink-0', className)}
		fill="currentColor"
		fill-rule="evenodd"
		aria-hidden="true"
		focusable="false"
	>
		<path
			d="M9.205 8.658v-2.26c0-.19.072-.333.238-.428l4.543-2.616c.619-.357 1.356-.523 2.117-.523 2.854 0 4.662 2.212 4.662 4.566 0 .167 0 .357-.024.547l-4.71-2.759a.797.797 0 00-.856 0l-5.97 3.473zm10.609 8.8V12.06c0-.333-.143-.57-.429-.737l-5.97-3.473 1.95-1.118a.433.433 0 01.476 0l4.543 2.617c1.309.76 2.189 2.378 2.189 3.948 0 1.808-1.07 3.473-2.76 4.163zM7.802 12.703l-1.95-1.142c-.167-.095-.239-.238-.239-.428V5.899c0-2.545 1.95-4.472 4.591-4.472 1 0 1.927.333 2.712.928L8.23 5.067c-.285.166-.428.404-.428.737v6.898zM12 15.128l-2.795-1.57v-3.33L12 8.658l2.795 1.57v3.33L12 15.128zm1.796 7.23c-1 0-1.927-.332-2.712-.927l4.686-2.712c.285-.166.428-.404.428-.737v-6.898l1.974 1.142c.167.095.238.238.238.428v5.233c0 2.545-1.974 4.472-4.614 4.472zm-5.637-5.303l-4.544-2.617c-1.308-.761-2.188-2.378-2.188-3.948A4.482 4.482 0 014.21 6.327v5.423c0 .333.143.571.428.738l5.947 3.449-1.95 1.118a.432.432 0 01-.476 0zm-.262 3.9c-2.688 0-4.662-2.021-4.662-4.519 0-.19.024-.38.047-.57l4.686 2.71c.286.167.571.167.856 0l5.97-3.448v2.26c0 .19-.07.333-.237.428l-4.543 2.616c-.619.357-1.356.523-2.117.523zm5.899 2.83a5.947 5.947 0 005.827-4.756C22.287 18.339 24 15.84 24 13.296c0-1.665-.713-3.282-1.998-4.448.119-.5.19-.999.19-1.498 0-3.401-2.759-5.947-5.946-5.947-.642 0-1.26.095-1.88.31A5.962 5.962 0 0010.205 0a5.947 5.947 0 00-5.827 4.757C1.713 5.447 0 7.945 0 10.49c0 1.666.713 3.283 1.998 4.448-.119.5-.19 1-.19 1.499 0 3.401 2.759 5.946 5.946 5.946.642 0 1.26-.095 1.88-.309a5.96 5.96 0 004.162 1.713z"
		/>
	</svg>
{:else if brand === 'deepseek'}
	<!-- DeepSeek logo (@lobehub/icons-static-svg, MIT) -->
	<svg viewBox="0 0 24 24" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<path
			d="M23.748 4.482c-.254-.124-.364.113-.512.234-.051.039-.094.09-.137.136-.372.397-.806.657-1.373.626-.829-.046-1.537.214-2.163.848-.133-.782-.575-1.248-1.247-1.548-.352-.156-.708-.311-.955-.65-.172-.241-.219-.51-.305-.774-.055-.16-.11-.323-.293-.35-.2-.031-.278.136-.356.276-.313.572-.434 1.202-.422 1.84.027 1.436.633 2.58 1.838 3.393.137.093.172.187.129.323-.082.28-.18.552-.266.833-.055.179-.137.217-.329.14a5.526 5.526 0 01-1.736-1.18c-.857-.828-1.631-1.742-2.597-2.458a11.365 11.365 0 00-.689-.471c-.985-.957.13-1.743.388-1.836.27-.098.093-.432-.779-.428-.872.004-1.67.295-2.687.684a3.055 3.055 0 01-.465.137 9.597 9.597 0 00-2.883-.102c-1.885.21-3.39 1.102-4.497 2.623C.082 8.606-.231 10.684.152 12.85c.403 2.284 1.569 4.175 3.36 5.653 1.858 1.533 3.997 2.284 6.438 2.14 1.482-.085 3.133-.284 4.994-1.86.47.234.962.327 1.78.397.63.059 1.236-.03 1.705-.128.735-.156.684-.837.419-.961-2.155-1.004-1.682-.595-2.113-.926 1.096-1.296 2.746-2.642 3.392-7.003.05-.347.007-.565 0-.845-.004-.17.035-.237.23-.256a4.173 4.173 0 001.545-.475c1.396-.763 1.96-2.015 2.093-3.517.02-.23-.004-.467-.247-.588zM11.581 18c-2.089-1.642-3.102-2.183-3.52-2.16-.392.024-.321.471-.235.763.09.288.207.486.371.739.114.167.192.416-.113.603-.673.416-1.842-.14-1.897-.167-1.361-.802-2.5-1.86-3.301-3.307-.774-1.393-1.224-2.887-1.298-4.482-.02-.386.093-.522.477-.592a4.696 4.696 0 011.529-.039c2.132.312 3.946 1.265 5.468 2.774.868.86 1.525 1.887 2.202 2.891.72 1.066 1.494 2.082 2.48 2.914.348.292.625.514.891.677-.802.09-2.14.11-3.054-.614zm1-6.44a.306.306 0 01.415-.287.302.302 0 01.2.288.306.306 0 01-.31.307.303.303 0 01-.304-.308zm3.11 1.596c-.2.081-.399.151-.59.16a1.245 1.245 0 01-.798-.254c-.274-.23-.47-.358-.552-.758a1.73 1.73 0 01.016-.588c.07-.327-.008-.537-.239-.727-.187-.156-.426-.199-.688-.199a.559.559 0 01-.254-.078c-.11-.054-.2-.19-.114-.358.028-.054.16-.186.192-.21.356-.202.767-.136 1.146.016.352.144.618.408 1.001.782.391.451.462.576.685.914.176.265.336.537.445.848.067.195-.019.354-.25.452z"
			fill="#4D6BFE"
		/>
	</svg>
{:else if brand === 'mistral'}
	<!-- Official Mistral logo (@lobehub/icons-static-svg, MIT) -->
	<svg viewBox="0 0 24 24" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<path d="M3.428 3.4h3.429v3.428H3.428V3.4zm13.714 0h3.43v3.428h-3.43V3.4z" fill="gold" />
		<path
			d="M3.428 6.828h6.857v3.429H3.429V6.828zm10.286 0h6.857v3.429h-6.857V6.828z"
			fill="#FFAF00"
		/>
		<path d="M3.428 10.258h17.144v3.428H3.428v-3.428z" fill="#FF8205" />
		<path
			d="M3.428 13.686h3.429v3.428H3.428v-3.428zm6.858 0h3.429v3.428h-3.429v-3.428zm6.856 0h3.43v3.428h-3.43v-3.428z"
			fill="#FA500F"
		/>
		<path d="M0 17.114h10.286v3.429H0v-3.429zm13.714 0H24v3.429H13.714v-3.429z" fill="#E10500" />
	</svg>
{:else if brand === 'grok'}
	<!-- Official Grok logo (@lobehub/icons-static-svg, MIT) -->
	<svg
		viewBox="0 0 24 24"
		class={cn('shrink-0', className)}
		fill="currentColor"
		fill-rule="evenodd"
		aria-hidden="true"
		focusable="false"
	>
		<path
			d="M9.27 15.29l7.978-5.897c.391-.29.95-.177 1.137.272.98 2.369.542 5.215-1.41 7.169-1.951 1.954-4.667 2.382-7.149 1.406l-2.711 1.257c3.889 2.661 8.611 2.003 11.562-.953 2.341-2.344 3.066-5.539 2.388-8.42l.006.007c-.983-4.232.242-5.924 2.75-9.383.06-.082.12-.164.179-.248l-3.301 3.305v-.01L9.267 15.292M7.623 16.723c-2.792-2.67-2.31-6.801.071-9.184 1.761-1.763 4.647-2.483 7.166-1.425l2.705-1.25a7.808 7.808 0 00-1.829-1A8.975 8.975 0 005.984 5.83c-2.533 2.536-3.33 6.436-1.962 9.764 1.022 2.487-.653 4.246-2.34 6.022-.599.63-1.199 1.259-1.682 1.925l7.62-6.815"
		/>
	</svg>
{:else if brand === 'meta'}
	<!-- Meta infinity mark -->
	<svg
		viewBox="0 0 24 24"
		class={cn('shrink-0', className)}
		fill="none"
		aria-hidden="true"
		focusable="false"
	>
		<path
			d="M4.2 14.8c0-3.4 2.1-6.8 4.4-6.8 1.5 0 2.5 1.1 3.4 2.8.9-1.7 1.9-2.8 3.4-2.8 2.3 0 4.4 3.4 4.4 6.8 0 2.1-1.1 3.2-2.7 3.2-1.7 0-2.9-1.5-5.1-5.1-2.2 3.6-3.4 5.1-5.1 5.1-1.6 0-2.7-1.1-2.7-3.2Z"
			stroke="#0082FB"
			stroke-width="2.2"
			stroke-linejoin="round"
		/>
	</svg>
{:else if brand === 'qwen'}
	<!-- Official Qwen logo (@lobehub/icons-static-svg, MIT) -->
	<svg viewBox="0 0 24 24" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<path
			d="M19.713 2.825h-5.907c0-.251-.066-.503-.196-.728L12.819.728A1.46 1.46 0 0 0 11.559 0h-1.58c-.52 0-1 .275-1.26.728l-2.42 4.19a1.45 1.45 0 0 0 0 1.453l.791 1.37c.26.448.74.727 1.26.727h11.36c.52 0 1-.275 1.26-.728l.79-1.37a1.45 1.45 0 0 0 0-1.451l-.79-1.37a1.46 1.46 0 0 0-1.26-.728zM.195 9.905l2.951 5.115a1.46 1.46 0 0 0-.531.531l-.791 1.37a1.45 1.45 0 0 0 0 1.452l.79 1.37c.26.448.74.727 1.26.727h4.84c.52 0 1-.275 1.26-.728l.79-1.37a1.45 1.45 0 0 0 0-1.451L5.086 7.083a1.46 1.46 0 0 0-1.26-.728h-1.58c-.52 0-1 .276-1.26.728l-.79 1.37a1.45 1.45 0 0 0 0 1.452m15.888 13.367 2.951-5.115c.217.125.469.196.728.196h1.582c.52 0 1-.275 1.26-.728l.79-1.37a1.45 1.45 0 0 0 0-1.451l-2.42-4.191a1.46 1.46 0 0 0-1.259-.728h-1.582c-.52 0-1 .276-1.259.728l-5.678 9.838a1.45 1.45 0 0 0 0 1.452l.79 1.37c.26.448.74.727 1.26.727h1.582c.52 0 1-.275 1.26-.728z"
			fill="#082dff"
		/>
	</svg>
{:else if brand === 'kimi'}
	<!-- Official Kimi logo (@lobehub/icons-static-svg, MIT) -->
	<svg viewBox="0 0 24 24" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<path
			d="M21.846 0a1.923 1.923 0 110 3.846H20.15a.226.226 0 01-.227-.226V1.923C19.923.861 20.784 0 21.846 0z"
			fill="#1783FF"
		/>
		<path
			d="M11.065 11.199l7.257-7.2c.137-.136.06-.41-.116-.41H14.3a.164.164 0 00-.117.051l-7.82 7.756c-.122.12-.302.013-.302-.179V3.82c0-.127-.083-.23-.185-.23H3.186c-.103 0-.186.103-.186.23V19.77c0 .128.083.23.186.23h2.69c.103 0 .186-.102.186-.23v-3.25c0-.069.025-.135.069-.178l2.424-2.406a.158.158 0 01.205-.023l6.484 4.772a7.677 7.677 0 003.453 1.283c.108.012.2-.095.2-.23v-3.06c0-.117-.07-.212-.164-.227a5.028 5.028 0 01-2.027-.807l-5.613-4.064c-.117-.078-.132-.279-.028-.381z"
			fill="currentColor"
		/>
	</svg>
{:else if brand === 'openrouter'}
	<!-- Official OpenRouter logo (@lobehub/icons-static-svg, MIT) -->
	<svg
		viewBox="0 0 24 24"
		class={cn('shrink-0', className)}
		fill="currentColor"
		fill-rule="evenodd"
		aria-hidden="true"
		focusable="false"
	>
		<path
			d="M18.654 3.87a5.087 5.087 0 110 10.174L23.7 19.09c.64.641.187 1.737-.72 1.737H8.48a8.479 8.479 0 010-16.958h10.175zM8.479 7.26a5.087 5.087 0 100 10.176 5.087 5.087 0 000-10.175z"
		/>
	</svg>
{:else if brand === 'groq'}
	<!-- Official Groq logo (@lobehub/icons-static-svg, MIT) -->
	<svg
		viewBox="0 0 24 24"
		class={cn('shrink-0', className)}
		fill="#F55036"
		fill-rule="evenodd"
		aria-hidden="true"
		focusable="false"
	>
		<path
			d="M12.036 2c-3.853-.035-7 3-7.036 6.781-.035 3.782 3.055 6.872 6.908 6.907h2.42v-2.566h-2.292c-2.407.028-4.38-1.866-4.408-4.23-.029-2.362 1.901-4.298 4.308-4.326h.1c2.407 0 4.358 1.915 4.365 4.278v6.305c0 2.342-1.944 4.25-4.323 4.279a4.375 4.375 0 01-3.033-1.252l-1.851 1.818A7 7 0 0012.029 22h.092c3.803-.056 6.858-3.083 6.879-6.816v-6.5C18.907 4.963 15.817 2 12.036 2z"
		/>
	</svg>
{:else if brand === 'antigravity'}
	<!-- Official Google Antigravity logo (@lobehub/icons-static-svg, MIT) -->
	<svg viewBox="0 0 24 24" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<mask id="{uid}-agy-0" maskUnits="userSpaceOnUse" x="0" y="1" width="24" height="23">
			<path
				d="M21.751 22.607c1.34 1.005 3.35.335 1.508-1.508C17.73 15.74 18.904 1 12.037 1 5.17 1 6.342 15.74.815 21.1c-2.01 2.009.167 2.511 1.507 1.506 5.192-3.517 4.857-9.714 9.715-9.714 4.857 0 4.522 6.197 9.714 9.715z"
				fill="#fff"
			/>
		</mask>
		<g mask="url(#{uid}-agy-0)">
			<g filter="url(#{uid}-agy-1)">
				<path
					d="M-1.018-3.992c-.408 3.591 2.686 6.89 6.91 7.37 4.225.48 7.98-2.043 8.387-5.633.408-3.59-2.686-6.89-6.91-7.37-4.225-.479-7.98 2.043-8.387 5.633z"
					fill="#FFE432"
				/>
			</g>
			<g filter="url(#{uid}-agy-2)">
				<path
					d="M15.269 7.747c1.058 4.557 5.691 7.374 10.348 6.293 4.657-1.082 7.575-5.653 6.516-10.21-1.058-4.556-5.691-7.374-10.348-6.292-4.657 1.082-7.575 5.653-6.516 10.21z"
					fill="#FC413D"
				/>
			</g>
			<g filter="url(#{uid}-agy-3)">
				<path
					d="M-12.443 10.804c1.338 4.703 7.36 7.11 13.453 5.378 6.092-1.733 9.947-6.95 8.61-11.652C8.282-.173 2.26-2.58-3.833-.848-9.925.884-13.78 6.1-12.443 10.804z"
					fill="#00B95C"
				/>
			</g>
			<g filter="url(#{uid}-agy-4)">
				<path
					d="M-12.443 10.804c1.338 4.703 7.36 7.11 13.453 5.378 6.092-1.733 9.947-6.95 8.61-11.652C8.282-.173 2.26-2.58-3.833-.848-9.925.884-13.78 6.1-12.443 10.804z"
					fill="#00B95C"
				/>
			</g>
			<g filter="url(#{uid}-agy-5)">
				<path
					d="M-7.608 14.703c3.352 3.424 9.126 3.208 12.896-.483 3.77-3.69 4.108-9.459.756-12.883C2.69-2.087-3.083-1.871-6.853 1.82c-3.77 3.69-4.108 9.458-.755 12.883z"
					fill="#00B95C"
				/>
			</g>
			<g filter="url(#{uid}-agy-6)">
				<path
					d="M9.932 27.617c1.04 4.482 5.384 7.303 9.7 6.3 4.316-1.002 6.971-5.448 5.93-9.93-1.04-4.483-5.384-7.304-9.7-6.301-4.316 1.002-6.971 5.448-5.93 9.93z"
					fill="#3186FF"
				/>
			</g>
			<g filter="url(#{uid}-agy-7)">
				<path
					d="M2.572-8.185C.392-3.329 2.778 2.472 7.9 4.771c5.122 2.3 11.042.227 13.222-4.63 2.18-4.855-.205-10.656-5.327-12.955-5.122-2.3-11.042-.227-13.222 4.63z"
					fill="#FBBC04"
				/>
			</g>
			<g filter="url(#{uid}-agy-8)">
				<path
					d="M-3.267 38.686c-5.277-2.072 3.742-19.117 5.984-24.83 2.243-5.712 8.34-8.664 13.616-6.592 5.278 2.071 11.533 13.482 9.29 19.195-2.242 5.713-23.613 14.298-28.89 12.227z"
					fill="#3186FF"
				/>
			</g>
			<g filter="url(#{uid}-agy-9)">
				<path
					d="M28.71 17.471c-1.413 1.649-5.1.808-8.236-1.878-3.135-2.687-4.531-6.201-3.118-7.85 1.412-1.649 5.1-.808 8.235 1.878s4.532 6.2 3.119 7.85z"
					fill="#749BFF"
				/>
			</g>
			<g filter="url(#{uid}-agy-10)">
				<path
					d="M18.163 9.077c5.81 3.93 12.502 4.19 14.946.577 2.443-3.612-.287-9.727-6.098-13.658-5.81-3.931-12.502-4.19-14.946-.577-2.443 3.612.287 9.727 6.098 13.658z"
					fill="#FC413D"
				/>
			</g>
			<g filter="url(#{uid}-agy-11)">
				<path
					d="M-.915 2.684c-1.44 3.473-.97 6.967 1.05 7.804 2.02.837 4.824-1.3 6.264-4.772 1.44-3.473.97-6.967-1.05-7.804-2.02-.837-4.824 1.3-6.264 4.772z"
					fill="#FFEE48"
				/>
			</g>
		</g>
		<defs>
			<filter
				id="{uid}-agy-1"
				x="-3.288"
				y="-11.917"
				width="19.838"
				height="17.587"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="1.117" />
			</filter>
			<filter
				id="{uid}-agy-2"
				x="4.251"
				y="-13.493"
				width="38.9"
				height="38.565"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="5.4" />
			</filter>
			<filter
				id="{uid}-agy-3"
				x="-21.889"
				y="-10.592"
				width="40.955"
				height="36.517"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="4.591" />
			</filter>
			<filter
				id="{uid}-agy-4"
				x="-21.889"
				y="-10.592"
				width="40.955"
				height="36.517"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="4.591" />
			</filter>
			<filter
				id="{uid}-agy-5"
				x="-19.099"
				y="-10.278"
				width="36.632"
				height="36.595"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="4.591" />
			</filter>
			<filter
				id="{uid}-agy-6"
				x=".981"
				y="8.758"
				width="33.533"
				height="34.087"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="4.363" />
			</filter>
			<filter
				id="{uid}-agy-7"
				x="-6.143"
				y="-21.659"
				width="35.978"
				height="35.276"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="3.954" />
			</filter>
			<filter
				id="{uid}-agy-8"
				x="-11.96"
				y="-.46"
				width="45.114"
				height="46.523"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="3.531" />
			</filter>
			<filter
				id="{uid}-agy-9"
				x="10.485"
				y=".58"
				width="25.094"
				height="24.054"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="3.159" />
			</filter>
			<filter
				id="{uid}-agy-10"
				x="5.833"
				y="-12.467"
				width="33.508"
				height="30.007"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="2.669" />
			</filter>
			<filter
				id="{uid}-agy-11"
				x="-8.355"
				y="-8.876"
				width="22.194"
				height="26.151"
				filterUnits="userSpaceOnUse"
				color-interpolation-filters="sRGB"
			>
				<feFlood flood-opacity="0" result="BackgroundImageFix" />
				<feBlend in="SourceGraphic" in2="BackgroundImageFix" result="shape" />
				<feGaussianBlur stdDeviation="3.303" />
			</filter>
		</defs>
	</svg>
{:else if brand === 'opencode'}
	<!-- OpenCode mark -->
	<svg
		viewBox="0 0 512 512"
		class={cn('shrink-0 rounded-[3px]', className)}
		aria-hidden="true"
		focusable="false"
	>
		<rect width="512" height="512" fill="#131010" />
		<path d="M320 224V352H192V224H320Z" fill="#5A5858" />
		<path
			fill-rule="evenodd"
			clip-rule="evenodd"
			d="M384 416H128V96H384V416ZM320 160H192V352H320V160Z"
			fill="white"
		/>
	</svg>
{:else if brand === 'pi'}
	<!-- Pi Coding Agent mark -->
	<svg viewBox="0 0 560 560" class={cn('shrink-0', className)} aria-hidden="true" focusable="false">
		<path d="M420 280H280V140H0V0H420V280Z" fill="currentColor" />
		<path d="M560 560H420V280H560V560Z" fill="currentColor" />
		<path d="M140 560H0V140H140V280H280V420H140V560Z" fill="currentColor" />
	</svg>
{:else if brand === 'omp'}
	<!-- Oh My Pi mark -->
	<svg
		viewBox="0 0 120 90"
		class={cn('shrink-0 rounded-[3px] bg-[#0d0d0d] p-0.5', className)}
		aria-hidden="true"
		focusable="false"
	>
		<rect x="10" y="8" width="100" height="12" rx="2" fill="#fafafa" />
		<rect x="25" y="20" width="12" height="62" rx="2" fill="#fafafa" />
		<rect x="75" y="20" width="12" height="45" rx="2" fill="#fafafa" />
		<rect x="71" y="55" width="20" height="16" rx="3" fill="#f97316" />
		<rect x="76" y="59" width="3" height="8" rx="1" fill="#0d0d0d" />
		<rect x="82" y="59" width="3" height="8" rx="1" fill="#0d0d0d" />
	</svg>
{:else}
	<Cpu class={cn('shrink-0', className)} />
{/if}
