import { createApp, h, reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import DocumentPreview from '../../src/components/document-preview.vue'

const sourceBlob = await (await fetch('/meeting.wav')).blob()
const state = reactive({ active: true, start: 2 })
Object.assign(window, { playerState: state })
const times = (start: number) => [{ type: 'time', start_ms: start * 1000, end_ms: (start + 1) * 1000 }]
const app = createApp({
  render: () => h(DocumentPreview, {
    active: state.active, fileName: 'meeting.wav', fileType: 'wav', sourceBlob, sourceMode: true, knowledgeId: 'doc',
    locate: { token: state.start, locators: state.start < 0 ? [] : times(state.start) },
  }),
})
app.use(createI18n({ legacy: false, locale: 'en', missingWarn: false, fallbackWarn: false }))
app.component('TButton', { render() { return h('button', this.$slots.default?.()) } })
app.component('TIcon', { render: () => null })
app.mount('#root')
