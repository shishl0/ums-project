# Test report, week 13

Team 12, University Management System. Part of Testing, Analytics & Integration: "kaz language bug / test report: psychology".

This report covers the changes of week 13: the new interface, the med center, the timetable of free rooms, notifications and the check-in by the student, export and import of files, the optimization, and the Kazakh language. "Psychology" is read as the psychology of the user: how the interface fits the way people perceive and decide, checked against the well-known laws of UX in part 5, with a plan for a test with real people in part 6.

## 1. Summary

| | |
|---|---|
| Automatic tests | 325: 324 run every time and pass, 1 load test runs on demand (`UMS_LOAD=1`). Week 12 ended with 194. |
| Race detector | `go test -race ./...` passes. |
| Browser tests | 360 pages (3 roles × 3 languages × 4 screen widths): nothing scrolls sideways, spills out or is cut; no English left on Kazakh pages. A second test signs in with two tabs and a second device (part 4b). |
| Manual checks | 35 checks in the browser, all passed (part 3). |
| Kazakh bugs found | 3, all fixed and covered by tests (part 4). |
| Sign-in bugs found | 6, all fixed and covered by tests (part 4b). One account now has one session. |
| Other bugs found after week 13 | 6, all fixed (part 4c): crooked tables, a med center booking that could not be cancelled, a check-in for a lesson that is over, grades that did not follow the syllabus, a sidebar cut off in Kazakh, names that stayed in Russian on English and Kazakh pages. |
| Response time | Every main address answers in under 7 ms (median) on a laptop, far under the 400 ms of the Doherty threshold (part 5). |

## 2. Automatic tests

Run with `go test -race -count=1 ./...` against PostgreSQL 16. Each test starts from fresh demo data.

| Area | File | Tests | What is checked |
|---|---|---|---|
| Med center | `medcenter_test.go` | 29 | Slots of a day (free, taken, past, days off, at most 14 days ahead), booking and every refusal, overlapping visits, cancel limits, roles, filters of the desk. |
| Check-in by the student | `checkin_test.go` | 16 | Opening and closing, the code, the 5-try limit, double check-in, mark the rest absent, another course or another instructor. |
| Notifications | `notifications_test.go` | 9 | Each kind is made exactly when it should be and never twice; marking as read; only one's own. |
| Export | `export_test.go` | 13 | CSV for Excel (byte order mark, `;`, quotes, line breaks, Cyrillic, decimal comma, formulas), three languages, access. |
| Import | `import_test.go` | 10 | A check changes nothing; separators; byte order mark; column order; every reason to skip a row; duplicates; 500 rows at most. |
| Optimization | `optimize_test.go`, `load_test.go` | 9 + 1 | gzip, ETag and 304; the new queries give the same answers as the old loops; the load test (on demand). |
| Free rooms timetable | `roomday_test.go` | 4 | Lessons per room, earliest first; online and sport rooms left out; buildings; the rules. |
| Languages | `i18n_test.go`, `web/i18n_test.go` | 11 + 5 | Every message and every page text has Russian and Kazakh; every server message comes back translated in both; no Kazakh text is English; placeholders kept; a name with an initial does not break a message. |
| Database | `schema_test.go` | 1 | A database of an older version is noticed by its missing tables. |
| Caching | `cache_test.go` | 3 | Versioned page files kept for a year; 304 with no body for unchanged data; a new tag after a change; tags differ by person. |
| Grades as in the syllabus | `grading_test.go` | 11 | The letter scale A..F and its GPA points, the three rules of an F (absences, no admission, a low final), the parts one by one, publishing, absences without grades, the pages; the early warning of a retake (below half of the 1st attestation, no admission, a low final), told once, also after a correction. |
| One login per account | `session_test.go`, `session_browser_test.go` | 9 + 1 | A second login ends the first session and that device is told why; 10 logins at the same moment leave one session; the database refuses a second one; the office's new password, new login and deletion give their reasons; reasons survive the reset and are translated; in Chrome, two tabs follow each other's login and logout. |
| Names in three languages | `names_test.go` | 12 | Every shape of an answer is walked (lists, maps, pointers); rooms by their building; the Latin spelling of Cyrillic names; the catalog, grades, news and the registrar's lists in each language; names inside refusals, notifications and CSV files; admin forms keep the stored name; the Translations tab, its rules and roles; `translations.json` from the WSP folder; the search in any language; WSP news posted in three languages become one. |
| Layout and Kazakh in a browser | `layout_test.go` | 1 | 360 pages in Chrome (1280, 1024, 820 and 390 px): no sideways scrolling, nothing spills out, is cut or sticks out, no cut placeholders; Kazakh pages have no English that Russian pages have not. |
| Earlier weeks | the other files | 182 | Enrollment rules, attendance, retakes, admin panel, search, security, WSP data. They still pass, so week 13 broke nothing. |

New tests in week 13: 119 (100 for the plan, 10 for one login per account, 12 for the grades, the early retake warning and the check-in rule; 3 old grade tests were replaced). After it, 12 more for names in three languages.

## 3. Manual checks in the browser

Done on the local server in Chrome, 1280 px wide and 375 px (phone), in light and dark theme.

| # | Check | Expected | Result |
|---|---|---|---|
| 1 | Open the login page | Demo accounts as a list with initials; the language switch works | Pass |
| 2 | Log in as the registrar with one press | Home page with the greeting, today's date and counting numbers | Pass |
| 3 | Choose Light, then Dark | The whole site changes colour; the thumb of the switch glides | Pass |
| 4 | Admin: switch the tabs | The thumb slides to the chosen tab; the right list appears | Pass |
| 5 | Phone width: the tab bar, More, the reset dialog | Four pages at the bottom, the rest in a drawer; the dialog slides up from the bottom | Pass |
| 6 | Free rooms, Thursday 08-10, Tiles | 65 of 140 rooms free, by building, each with the bar of its day | Pass |
| 7 | Free rooms, Timeline | Lessons as blocks; lessons inside the chosen time in orange | Pass |
| 8 | Instructor A: Attendance, CS101, Open check-in | A 4-digit code in big digits and the minutes left | Pass |
| 9 | Student One: home page | The Check in card and the bell with 1 | Pass |
| 10 | Student One types the code | "You are checked in for CS101. You are marked present." | Pass |
| 11 | Student One opens the bell | The check-in notification; the count disappears after reading | Pass |
| 12 | Student One: Med center, a doctor, a day, a time | Free times as buttons; the chosen time highlighted; the student's own visit marked | Pass |
| 13 | Registrar: Med center in the dark theme | Today's visits with Mark done and Cancel | Pass |
| 14 | Registrar: Reports, export in Kazakh | The file starts with the byte order mark, uses `;`, headers in Kazakh | Pass |
| 15 | The page files on a second visit | The server answers 304 (nothing sent again), with gzip | Pass |
| 16 | Switch to KZ, look at dates | "Бейсенбі, 26 қараша" and "2026 ж. 26 қараша, 21:57" | Pass |
| 17 | Admin: Students, Instructors, Students, Instructors | The heading and the tabs stay the same elements; the instructors are asked for once, the second time nothing is sent | Pass |
| 18 | Instructor A: save a grade of 77 | Only the letter and the average light up; the rest of the page stays | Pass |
| 19 | Free rooms on a phone: switch from 08-10 to 14-16 | The tiles change in place, the count and the changed rows light up | Pass |
| 20 | Change the language, then the theme | The language cross-fades, the theme spreads as a circle; motion is full also with the system's Reduce motion on | Pass |
| 21 | Courses: press Free seats three times; on a phone press the Score chip | Largest first, then smallest first, then the page's order; the rows glide; on a phone the table is cards and still sorts | Pass |
| 22 | Student Four logged in; the same account logs in on a second device | The second device: "This account was open on another device. The session there has ended." | Pass |
| 23 | The first device opens another page | The login page: "You were signed out: this account was opened on another device." | Pass |
| 24 | Checks 22-23 in Russian and Kazakh | "Сеанс завершён: в этот аккаунт вошли на другом устройстве." and "Сеанс аяқталды: бұл аккаунтқа басқа құрылғыдан кірді." | Pass |
| 25 | The registrar in two tabs; log out in one | The other tab shows the login page by itself: "You logged out in another tab." | Pass |
| 26 | The registrar opens the Reset dialog; the account logs in on another device; the page checks the session | The dialog closes; the login page shows the reason | Pass |
| 27 | Log out from the Courses page | The login page is drawn once; the address loses the page | Pass |
| 28 | Instructor A, Grades: Student Two gets 15 and 14,4 | While typing: total 29.4, the final field locks, F "Not admitted to the final"; Save: "Grade saved: 29.4 (F)" | Pass |
| 29 | Student Three, My grades, in English, Russian and Kazakh | The parts, the total and the letter (CS110 78 B-, EN101 88 B+, PH110 64 C-, MA201 43 without a letter); the card with the scale | Pass |
| 30 | Courses at 1280 px in three languages; the grades at 820 px | Tables, not cards; no word broken inside, no badge on two lines | Pass |
| 31 | Student books the nurse 35 minutes ahead | The Cancel button is there; cancelling works | Pass |
| 32 | Instructor A, Attendance on a Friday | No Open check-in button: "A check-in opens only during the lesson: Mon 10:00-11:30"; the server refuses too | Pass |
| 33 | Instructor A gives Student Two 12 for the 1st attestation; Student Two opens the bell and My grades | While typing: "Retake risk: 17.5 needed in Att. 2"; the student's notification "Retake risk in CS101: 12 of 30 for the 1st attestation... at least 17.5 in the 2nd attestation", and the same hint on the grades page | Pass |
| 34 | With the real WSP catalog: Courses, News and Free rooms in EN, RU and KZ; the login page in KZ | Titles, teachers, rooms and buildings change with the language: a Russian title becomes English or Kazakh, a teacher is spelled in Latin letters, the building of the second campus is translated; WSP news posted in three languages show once; the demo names in Kazakh; the name in the sidebar follows the switch | Pass |
| 35 | Registrar: Admin, Translations; open a name, save | A table at 1280 px with the three texts of every name, 0 missing with the real data; the dialog saves and says "Переводы сохранены." | Pass |

## 4. Kazakh language: bugs found and fixed

| # | Bug | Cause | Fix | Test |
|---|---|---|---|---|
| 1 | Dates in Kazakh came out as "2026 M11 19" | Some browsers have no Kazakh month names for `toLocaleString("kk-KZ")` | The page writes Kazakh dates itself, with the month and day names in `ui.js` | Check 16 |
| 2 | A note of the WSP import with a teacher like "Test I." stayed in English | The note was cut into sentences at every ". ", also after the initial, so neither half was in the catalog | The longest run of pieces that the catalog knows is translated as one message (`translateSentences`) | `TestTranslateSentencesKeepsNamesWithInitials` |
| 3 | "E-mail" was left in Latin letters on Kazakh pages | The text was copied, not translated | "Эл. пошта" | `TestKazakhPageTextsAreNotEnglish` |

Also checked: no Kazakh text is a leftover copy of the Russian one, except shared words such as Курс, Аудитория, Логин; no Russian-only letters (ё, ъ, щ, э) in Kazakh texts; every placeholder is kept. A native speaker should still read the new texts once.

## 4b. Sign-in: bugs found and fixed

The rule asked for: one account, one person. Before, any number of devices could work in one account at the same time.

| # | Bug | Fix | Test |
|---|---|---|---|
| 1 | One account could be signed in on many devices at once | A new login ends the old session; `session.login` is UNIQUE, so the database refuses a second one. Logins at the same moment take turns (the account row is locked) | `TestNewLoginEndsTheSessionOnTheOtherDevice`, `TestTheDatabaseKeepsOneSessionPerAccount`, `TestLoginsAtTheSameMomentLeaveOneSession` |
| 2 | A device that was signed out only saw "Please log in first", with no reason | The server keeps why a session ended (`ended_session`: another login, a new password, a new login, a deleted account) and says it once; the login page shows it in the chosen language | `TestMeTellsWhyTheSessionEnded`, `TestSignedOutAccountsLearnTheReason`, `TestSignOutReasonsAreTranslated` |
| 3 | Logging in to another account in the same browser left the first session valid for 12 hours | The session this browser had ends at the new login | `TestLoginInTheSameBrowserIsNotAnotherDevice` |
| 4 | A login or a logout in one tab was not seen by the other tabs: they showed the old person and, for up to 30 seconds, the pages they remembered | The tab tells the others (BroadcastChannel); every tab also asks the server when it comes back into view, every 15 seconds, and on every page change | `TestBrowserTabsFollowTheSessionAndHearWhyItEnded` |
| 5 | After a session ended, an account of another role that logged in was greeted with "Access denied" for the page left in the address | Right after a login such a page quietly becomes the home page | `TestBrowserTabsFollowTheSessionAndHearWhyItEnded` |
| 6 | When a session ended, an open dialog or the notifications list stayed over the login page; a logout drew the login page twice | Both are closed when the login page opens; the logout clears the address without a second drawing | Checks 26 and 27 |

## 4c. Bugs found after week 13 and fixed

| # | Bug | Cause | Fix | Test |
|---|---|---|---|---|
| 1 | Tables looked crooked: a status or a title split in the middle of a word ("Con-firmed", "Lit-eracy"), while other columns had empty space; later a sort chevron stuck out of its header by 4 px | Words in cells could break anywhere, so the browser squeezed text columns first; the chevron was placed outside the room of its header | Words break only between words; only a very long Russian word in a course title (15 letters or more) may be hyphenated; the chevron has its own room; the grades are two narrower tables | `layout_test.go` (270 pages), checks 29-30 |
| 2 | A med center booking for the next free time could not be cancelled | A student could cancel only until 1 hour before the start | A student cancels until the appointment starts | `TestMedStudentCancelsUntilTheStart`, check 31 |
| 3 | A check-in could be opened for a lesson that was over, or on a day without a lesson | The check-in was opened "for today" at any time | Only while the lesson goes on (10 minutes before the start to the end); the window closes with the lesson | `TestCheckinOpensOnlyDuringTheLesson`, check 32 |
| 4 | Grades did not follow the syllabus: one score, letters A-F without plus or minus, F below 60 | The first version had a simple scale | Two attestations and a final, the scale and the F rules of the syllabus | `grading_test.go`, checks 28-29 |
| 5 | On a small laptop the sidebar in Kazakh was cut off: the language and theme switches and the Reset button went past its edge | The long label "Демо-деректерді қалпына келтіру" did not wrap and widened the whole bottom of the sidebar; the layout test did not try a width where the sidebar is narrow | The label wraps, the bottom of the sidebar never grows past it; the layout test now also runs at 1024 px | `layout_test.go` at 1024 px |
| 6 | On English and Kazakh pages course titles, teachers, departments, rooms and news stayed in Russian, as WSP gives them; the name in the sidebar kept the language of the login | Only the texts of the page were translated, not the data | A translation table for names, applied to every answer by tags; the Latin spelling of Cyrillic names; the name is asked again when the language changes | `names_test.go`, checks 34-35 |

## 5. Psychology of the user: the interface against the laws of UX

| Law | What it says | How the interface follows it |
|---|---|---|
| Jakob's law | People expect a site to work like the ones they already know. | The patterns of Apple's apps that students use every day: a sidebar, a tab bar at the bottom of a phone, sheets, large titles, sliding switches. |
| Hick's law | More choices, slower decisions. | Each role sees only its pages; a phone shows four of them, the rest under More. Times of day in free rooms and the med center are a few buttons, not a form. |
| Fitts's law | Big and near targets are hit faster. | Buttons and switches are at least 30-38 px high, list rows are whole buttons, the tab bar sits under the thumb, the main button of a form is full width on the login page. |
| Miller's law | People keep only a few things in mind at once. | A home page has 3-4 cards; numbers in 3 tiles; long lists have a filter and say how many are shown. |
| Doherty threshold | An answer within 400 ms keeps people focused. | Measured below. While a page loads, a blue line runs at the top; if the server is slow, the outline of the page shimmers, so the wait is felt as shorter. |
| Aesthetic-usability effect | A beautiful interface is felt to be easier. | One set of colours and type, soft spring motion, a dark theme. |
| Von Restorff effect | What stands out is remembered. | Statuses as coloured capsules (green, orange, red), a green dot on free rooms, a red line for now, a red count on the bell. |
| Peak-end rule | An experience is judged by its peak and its end. | A clear success at the end of each task: the banner with a check mark after enrolling, booking or checking in. |
| Goal-gradient effect | People push harder when they see the goal is near. | Attendance shows the hours left before the limit; the check-in shows the minutes left. |
| Law of common region | Things inside one border are seen as a group. | Cards group what belongs together; free rooms are grouped by building. |
| Accessibility | Motion can make some people unwell. | Colours have a contrast that reads in light and dark. Motion: the team chose full motion everywhere, so the system's Reduce motion is not followed; `UI.reducedMotion` in `ui.js` is the one place to bring it back. |

Response times, median of 21 requests, local server with demo data and the WSP catalog (338 courses, 2385 lessons):

| Address | Median | Slowest |
|---|---|---|
| Course catalog | 5.5 ms | 33.7 ms |
| Student's grades and attendance | 2.3 ms | 15.2 ms |
| Transcript | 3.5 ms | 8.2 ms |
| Notifications | 2.6 ms | 10.4 ms |
| Free times of a doctor | 3.6 ms | 10.7 ms |
| Rooms of a day (timetable) | 6.8 ms | 20.6 ms |
| Search | 3.4 ms | 10.0 ms |
| Attendance report | 2.3 ms | 3.8 ms |
| Free seats report | 3.5 ms | 5.5 ms |
| Export of the catalog | 3.4 ms | 9.0 ms |

Measured on a laptop; on the demo server the network adds its own time. The before-and-after numbers of the optimization, on a larger test database, are in the README under Optimization.

## 6. Test with real people (plan)

The laws above are a check by the team. A test with real students is the real proof, and its numbers must come from real people, so this part is a plan to run and fill in.

- **People:** 5 students who have not seen the new interface. Five people find most problems of an interface.
- **Tasks**, each timed, with success and errors noted:
  1. Find a free room for Thursday 14-16.
  2. Book a visit to the dentist for next week.
  3. Check in to a class with the code on the board.
  4. Download the list of your courses as a file.
  5. Switch to Kazakh and find how many hours of absence you have left.
- **After the tasks:** the 10 questions of the System Usability Scale (SUS), each from 1 (strongly disagree) to 5 (strongly agree):
  1. I think that I would like to use this system frequently.
  2. I found the system unnecessarily complex.
  3. I thought the system was easy to use.
  4. I think that I would need the support of a technical person to be able to use this system.
  5. I found the various functions in this system were well integrated.
  6. I thought there was too much inconsistency in this system.
  7. I would imagine that most people would learn to use this system very quickly.
  8. I found the system very cumbersome to use.
  9. I felt very confident using the system.
  10. I needed to learn a lot of things before I could get going with this system.
- **Score:** for odd questions take the answer minus 1, for even ones 5 minus the answer; add them up and multiply by 2.5. The result is 0-100; above 68 is better than average.

| Person | Task 1 | Task 2 | Task 3 | Task 4 | Task 5 | SUS |
|---|---|---|---|---|---|---|
| 1 | | | | | | |
| 2 | | | | | | |
| 3 | | | | | | |
| 4 | | | | | | |
| 5 | | | | | | |

## 7. Known limits

- The load test runs only on demand, because it takes time and needs a larger database.
- Pages do not refresh by themselves: a student sees a new check-in after reloading the page; the instructor's check-in panel refreshes every 5 seconds.
- The Kazakh texts follow a glossary but have not yet been read by a native speaker.
- The English and Kazakh names of the real WSP catalog were prepared with the help of an AI model; a person who knows the official names should check them (the office can fix any of them on the Translations tab).
- Attendance and running grades of real students from the WSP journal are still not loaded.
