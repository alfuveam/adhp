# ADHP

Educational context for programming practice with automated unit-test grading, instructor feedback, and spaced repetition.

## Language

### People

**Discente**:
A student who works through **Trilha**s, submits solutions to **Exercício do Discente**s, and completes scheduled **Repetição Espaçada** reviews.
_Avoid_: Aluno, student, user

**Docente**:
An instructor who authors **Trilha**s, **Lista**s, **Exercício Base**s, and **Feedback**s, and monitors **Discente** progress.
_Avoid_: Professor, teacher, admin

**Equipe**:
Everyone holding at least one **Acesso**. A person without any is a **Discente**.
_Avoid_: Staff, admins

**Acesso**:
A revocable permission of one person (Dono, Administrador, Docente, Moderação e suporte, Auditor). A person may hold several; what they allow adds up.
_Avoid_: Role, level, usertype

**Histórico**:
The record of what the **Equipe** changed, with the values before and after, from which a change can be undone.
_Avoid_: Audit log, activity

### Curriculum and Practice

**Trilha**:
A learning track authored by a **Docente** for a specific programming language (Go or Python), organizing **Lista**s in sequence.
_Avoid_: Course, module, path

**Lista**:
An ordered collection of **Exercício Base**s within a **Trilha**.
_Avoid_: Assignment, lesson, sheet

**Exercício Base**:
The canonical problem definition inside a **Lista**, containing starter code and automated unit tests authored by a **Docente**.
_Avoid_: Problem, template, challenge

**Exercício do Discente**:
A **Discente**'s personal instance of an **Exercício Base**, tracking whether it is unlocked, their current code, and whether their solution passed automated tests.
_Avoid_: Submission, attempt, draft

**Feedback**:
Guidance authored by a **Docente** and attached to an **Exercício Base** to help **Discente**s resolve difficulties.
_Avoid_: Hint, comment, review

### Spaced Repetition and Metrics

**Repetição Espaçada**:
The scheduled re-practice of a completed **Exercício Base** by a **Discente** after a configurable interval, tracked by repetition count and next due time.
_Avoid_: Review, drill, SRS

**Métrica de Aprendizagem**:
A timestamped behavioral record capturing a **Discente**'s exercise interactions, code execution outcomes, **Feedback** views, or **Repetição Espaçada** intervals for pedagogical analysis.
_Avoid_: Analytics, telemetry, log
