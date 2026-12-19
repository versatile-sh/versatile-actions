import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { MANIFEST_FIELD, formPost, openGithubWithManifest, submitFormPost } from './handoff'

const node = (tag: string) => {
  const n = {
    tag,
    method: '',
    action: '',
    hidden: false,
    type: '',
    name: '',
    value: '',
    submitted: false,
    children: [] as unknown[],
    append: (child: unknown) => {
      n.children.push(child)
    },
    submit: () => {
      n.submitted = true
    },
  }
  return n
}

const fakeDocument = () => {
  const made: ReturnType<typeof node>[] = []
  const body = node('body')
  vi.stubGlobal('document', {
    createElement: (tag: string) => {
      const created = node(tag)
      made.push(created)
      return created
    },
    body,
  })
  return { body, made }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

const handoff = { postUrl: 'https://github.com/settings/apps/new?state=abc', manifest: '{"name":"mitoshi"}' }

describe('formPost', () => {
  it('posts one manifest field to the address GitHub gave', () => {
    expect(formPost(handoff)).toEqual({
      action: handoff.postUrl,
      fields: [{ name: MANIFEST_FIELD, value: '{"name":"mitoshi"}' }],
    })
  })
})

describe('submitFormPost', () => {
  it('builds a hidden POST form with one hidden input and submits it', () => {
    const { body, made } = fakeDocument()
    submitFormPost(formPost(handoff))
    const [form, input] = made
    expect(form).toMatchObject({ tag: 'form', method: 'post', action: handoff.postUrl, hidden: true })
    expect(input).toMatchObject({
      tag: 'input',
      type: 'hidden',
      name: 'manifest',
      value: '{"name":"mitoshi"}',
    })
    expect(form?.children).toEqual([input])
    expect(body.children).toEqual([form])
    expect(form?.submitted).toBe(true)
  })

  it('sends the manifest as the value of the field and never as part of the address', () => {
    const { made } = fakeDocument()
    openGithubWithManifest(handoff)
    expect(made[0]?.action).not.toContain('mitoshi')
  })
})
