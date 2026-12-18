# Instruções para agentes de IA

## Skills

As skills ficam em `.agents/skills/` (versionadas, com origem e hash em `skills-lock.json`) e são
gerenciadas pelo `npx skills`. O Claude Code só lê `.claude/skills/`, então lá existe um link
simbólico por skill apontando para `.agents/skills/<nome>`. A pasta `.claude/skills/` está no
`.gitignore`: os links são locais e precisam ser recriados em um clone novo.

**Conflito de nome:** a skill `code-review` (mattpocock/skills) tem o mesmo nome do `/code-review`
nativo do Claude Code e o esconderia. Por isso o link dela se chama `code-review-spec`; o Claude Code
usa o nome da pasta do link, não o `name:` do `SKILL.md`. Não renomeie nem edite
`.agents/skills/code-review/` (quebraria o hash do lock e o `npx skills update`).

- `/code-review`: revisão de bugs nativa do Claude Code.
- `/code-review-spec`: revisão do mattpocock em dois eixos (padrões do repositório e especificação).

**Quando rodar este comando (na raiz do repositório):** depois de qualquer `npx skills add`,
`update` ou `experimental_install`, em um clone novo, ou se `.claude/skills/code-review` aparecer
de novo. Ele é idempotente: cria os links que faltam e desfaz o conflito.

```sh
mkdir -p .claude/skills
for s in .agents/skills/*/; do
  s=$(basename "$s"); n=$s; [ "$s" = code-review ] && n=code-review-spec
  [ -e ".claude/skills/$n" ] || ln -s "../../.agents/skills/$s" ".claude/skills/$n"
done
rm -f .claude/skills/code-review
find .claude/skills -xtype l -delete   # remove links de skills que foram removidas
```
