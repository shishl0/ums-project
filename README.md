# University Management System (UMS)

Our BIS semester project. It manages students, courses, instructors, complaints, news and transcripts.

The first version ran only in the browser. This version has a real backend: a Go server and a PostgreSQL database. The pages look the same, but all data and all rules now live on the server, where nobody can change them from the browser.

| What we promised | What was done |
|---|---|
| Convert the JavaScript code to Go | Every rule from `js/api.js` moved to `internal/api`. The Go functions keep the old names, so the two can be compared. |
| Complaints: backend, database, logic | Complaints are saved in PostgreSQL. A complaint cannot be marked Resolved without a reply, and the office sees who answered and when. |
| WSP integration | Real data comes from WSP one way: the course catalog, teachers, all lessons, news and the official transcript. See [Data from WSP](#data-from-wsp). |
| News and transcript | News page for everybody, written by the office or taken from WSP. Transcript with terms, GPA and credits, or the official one from WSP. |
| UX and UI | Small changes only: course search, all lessons of a course, final grades, status filter. The look stayed the same until week 13, when it was made anew: see [Interface](#interface). |
| More test cases | 325 automatic tests instead of 33: 324 run every time (two of them in a real browser), the load test on demand. See [TEST_REPORT.md](TEST_REPORT.md). |

Week 12 of the team plan, one line per member:

| Member | Promised | What was done |
|---|---|---|
| Application & Development | admin | An admin panel for the registrar's office: create, edit and delete students, instructors, courses (with prerequisites) and accounts; set a new password. A record with history cannot be deleted, and the message says why. See [Admin panel](#admin-panel). |
| Data & Database | attendance | The absence limit of the university: 30% of a course's hours, rounded down. Students see how many hours are left, instructors see who is at risk, and the office has a report. See [Attendance](#attendance). |
| Systems Analysis & Requirements | languages, news for the user, navigation | English, Russian and Kazakh, with a switch in the top bar; the server answers in the chosen language too. News for one audience or one course, and "News for me". A home page for every role and a search box in the top bar. |
| Architecture & Security | uniqueness / feature | The unique feature: free rooms and an instructor's week, from the 2385 real lessons of WSP. WSP itself cannot answer "which room is free on Thursday from 14 to 16". For staff only. See [Free rooms](#free-rooms-and-teachers). |
| Testing, Analytics & Integration | tests: attendance, news, retake, admin | 38 new tests: 32 in `week12_test.go` and 6 that check the translations. Also the retake rule they test: a course failed with an F can be taken again. See [Retakes](#retakes). |

Week 13 of the team plan:

| Member | Promised | What was done |
|---|---|---|
| Architecture & Security | med center online appointment / time table of free rooms more friendly | Students book a visit to the doctor, dentist, psychologist or nurse in free times, and cancel it; the office is the desk. See [Med center](#med-center). Free rooms show the whole day as tiles and as a timeline of rooms against hours. See [Free rooms](#free-rooms-and-teachers). |
| Data & Database | retake notification / attendance under the student's control | Notifications: a course to retake after an F, attendance warnings, replies to complaints, open check-ins, with a bell in the top bar. See [Notifications](#notifications). The student marks attendance with the instructor's 4-digit code, the KBTU way. See [Check-in by the student](#check-in-by-the-student). |
| Application & Development | optimization / import and export of files | Export to Excel (CSV) on every list, import of students and instructors from a file with a check first. Fewer database queries, gzip and caching: reports up to 5 times faster, pages 3 times lighter. See [Export and import](#export-and-import) and [Optimization](#optimization). |
| Systems Analysis & Requirements | design: animation / more friendly interface | The interface made anew in the style of Apple's apps: sidebar and tab bar, sheets, sliding switches, motion, a dark theme. See [Interface](#interface). |
| Testing, Analytics & Integration | kaz language bug / test report: psychology | Kazakh bugs fixed (dates, messages with initials, a text left in English) and the test report: 325 tests, a browser test of 360 pages, 35 checks in the browser, the interface against the laws of UX psychology, and a plan for a test with real students. See [TEST_REPORT.md](TEST_REPORT.md). |

Week 13, Application & Development in detail:

| Promised | What was done |
|---|---|
| Ability to import and export files | The course catalog, enrollments, both reports, a course's roster and the transcript download as files that Excel opens, with the column names in the chosen language. Students and instructors can be added from a CSV file, with a check first that saves nothing. See [Export and import](#export-and-import). |
| Optimization | Answers are compressed, browsers keep the page files, 4 indexes were added and 5 slow places in the code were rewritten. Each change was measured before and after, with the data of a whole faculty. See [Optimization](#optimization). |
| Tests | 33 new tests in `export_test.go`, `import_test.go`, `optimize_test.go` and the load test `load_test.go`. |
| One login per account (a bug fix after week 13) | One account can be open in one place only: a new login ends the old session, and the old device is told why. See [One login per account](#one-login-per-account). |
| Grades as in the syllabus (after week 13) | Two attestations of 30 points and a final exam of 40, the letter scale A to F of the university, and the three rules that make a course an F. See [Grades](#grades). |
| Names in three languages (after week 13) | Course titles, teachers, students, departments, rooms and news follow the language switch too, not only the texts of the page; the search finds them in any language, and the office fills in missing translations on a new Admin tab. See [Three languages](#three-languages). |

## Team

The tables above name members by role. Here is who is who, and which part of the code each one owns:

| Member | GitHub | Role | Parts of the code |
|---|---|---|---|
| Kanat | [shishl0](https://github.com/shishl0) | Application & Development | server and sign-in, student and instructor pages, grades by the syllabus, admin panel, CSV export and import, optimization, deploy |
| Aizere | [itbalyq](https://github.com/itbalyq) | Systems Analysis & Requirements | interface, three languages (pages, server messages and data), home page, news, search, transcript |
| Nuraslanbek | [Aslanbek2bit](https://github.com/Aslanbek2bit) | Data & Database | database schema and demo data, the attendance limit, notifications, check-in by code, import from WSP |
| Temirlan | [timazhu](https://github.com/timazhu) | Architecture & Security | free rooms and the instructor's week, med center, registrar's office, complaints |
| Nurdana | [nurdanayo](https://github.com/nurdanayo) | Testing, Analytics & Integration | enrollment and retake rules, automatic and browser tests, the test report |

[CODEOWNERS](.github/CODEOWNERS) shows the owner of every file. During the term the project lived in a shared folder; it moved to GitHub before the defense, so the commits carry that date.

## How to run

You need Docker and Go 1.26.

```
docker compose up -d db
go run .
```

Open <http://localhost:8090>. On the first start the server creates the tables and loads the demo data.

With `make` this is shorter:

| Command | What it does |
|---|---|
| `make run` | Starts the database and the site. |
| `make reset` | Drops all tables, loads the data again and starts the site. |
| `make test` | Runs all tests. |
| `make psql` | Opens an SQL console in the database. |
| `make stop` | Stops the database. |

The site works without the WSP data. It then has only the demo data.

## Demo accounts

Every password is `demo`. The login page lists these accounts, and one button logs you in.

| Role | Login | Name |
|---|---|---|
| Student | 25B000101 | Test Student One |
| Student | 25B000102 | Test Student Two |
| Student | 24B000105 | Test Student Three |
| Student | 25B000103 | Test Student Four |
| Instructor | instr.a@example.com | Test Instructor A |
| Instructor | instr.b@example.com | Test Instructor B |
| Instructor | instr.c@example.com | Test Instructor C |
| Instructor | instr.d@example.com | Test Instructor D |
| Registrar | registrar@example.com | Registrar Staff |

The data is now shared by everybody, so only the registrar has the **Reset demo data** button. It puts the starting data back and loads the WSP folder again. Nobody is signed out by it: the sessions are kept for every account that exists again after the reset.

One account can be open in one place only. When somebody else logs in with the same demo account, you are signed out and the login page says why. When several people try the demo at once, each should take a different account. See [One login per account](#one-login-per-account).

## Demo script for the teacher

Log in as the registrar and press **Reset demo data**.

| # | Log in as | Do this | You will see |
|---|---|---|---|
| 1 | Student One (`25B000101`) | Courses, find MA201, Enroll. Read the details, then Confirm. | Seats, prerequisites and instructor first (FR-03), then a green success message. |
| 2 | Student One | CS150, Enroll, Confirm. | Red "Time conflict with CS101 (Mon 10:00-11:30)" and a short list of alternatives (FR-01). |
| 3 | Student Three (`24B000105`) | CS101, Enroll, Confirm. | Red "Course is full" and a list of alternatives. |
| 4 | Student Two (`25B000102`) | CS201, Enroll, Confirm. Then try CS210. Then log in as Student One and try CS210. | Student Two is rejected twice because of missing prerequisites. Student One enrolls in CS210, because CS110 is Completed (BR-01). |
| 5 | Registrar | Enrollments, search `25B000102`, Cancel the CS101 row, type a reason. Open Free seats report and Activity log. Log in as Student Three and enroll in CS101. | CS101 now has 1 free seat, the cancellation is in the log, and Student Three gets the seat. |
| 6 | Instructor A | Grades, choose CS101. For Test Student Two type 45 in Att. 1 and Save. Then type 15 and 14,4 in the two attestations. Then 25, 24 and 33, and Save. | A red range error. With 29.4 for the attestations the final field locks and the letter is F, "Not admitted to the final", while typing. Then "Grade saved: 82 (B)". |
| 7 | Student One, then Registrar | Complaints, send one. As the registrar open it, choose Resolved and press Save with no reply. Then write a reply and save. As Student One open Complaints. | The first Save is refused. The student sees the reply with its date. |
| 8 | Instructor A, then Student One | Grades, CS101, Publish final grades. As Student One open Transcript. | CS101 moved from In progress to a finished term, with the GPA counted. |
| 9 | Any student | News. Choose a category. | Real news with the WSP badge, next to the news of the office. |
| 10 | Registrar | WSP import. Press Use sample lines, then Check, then Import. | Check shows what would happen and saves nothing. Import saves it, and it appears in the history. |
| 11 | Anyone | Press RU or KZ in the top bar, then try something that fails, for example enrolling in a full course. | Every page and every message of the server is in Russian or Kazakh. EN switches back. |
| 12 | Student Four (`25B000103`) | Home, then My grades. | MA201: 4.5 of 6 hours missed, half of the limit used. |
| 13 | Student Four | My grades, then Courses, CS110, Enroll. | CS110 has 52 points but an F: the final was 8, and 9.4 or less fails the course. "Retake possible": it can be retaken as attempt 2. |
| 14 | Instructor B | Home, then Free rooms: Thursday 10:00-12:00. Find an instructor by name and press Week. | Students at risk on the home page; free rooms from the WSP schedule; the instructor's week with the lesson that comes next. |
| 15 | Registrar | Admin: add a student, then try to delete Test Student One. Reports. Search for "Test" in the top bar. | The new student can log in with the new password. Student One has history, so the record stays. The report lists students at risk. Search finds courses, instructors, news and students. |
| 16 | Student One (`25B000101`) | Med center. Choose Test Doctor B, a day and a free time, type a reason, Book. Then choose Test Nurse D, a time, Book. | The appointment is under My appointments, and its time now says "Your appointment". The nurse is refused: at most 3 booked appointments, and the demo data already has two. |
| 17 | Registrar | Med center. On today's list press Mark done for Test Student Two's visit to the nurse at 08:30 (on a Sunday it is on Saturday). Then choose Test Doctor A and tomorrow, and press Show. | The visit is Done and in the Activity log. Tomorrow shows Student One's visit at 10:00 and the free times of the doctor. |
| 18 | Registrar | Reports: press **Export to Excel (CSV)** under each report and open the files in Excel. Press RU, open Courses and export again. | Excel opens the files at once, in columns. In the second file the column names, days and statuses are Russian, and hours have a decimal comma (4,5). |
| 19 | Registrar | Admin, Students, **Import from a file**. Press **Download a sample**, choose that file, press **Check**, then **Import**. Press **Import** once more, then open the Activity log. | Check lists both rows as new and saves nothing. Import adds them, and they can log in with the passwords from the file. The second Import skips both rows: "A student with this ID already exists." The log has "Import students". |
| 20 | Instructor A, then Student Three | My courses: **Export to Excel (CSV)** under CS101. As Student Three: Transcript, **Export to Excel (CSV)** next to Print. | The roster with score, letter and missed hours; the transcript with its terms, GPA and credits. |
| 21 | Registrar, then Instructor A, then Student One | A check-in opens only during the lesson, so first, as the registrar, open Courses and move CS101 to today, from a few minutes ago to an hour ahead. Then as Instructor A: Attendance, CS101, **Open check-in**. Then, in another browser, Student One: Home. Type the code and press Check in. Open the bell in the top bar. | The code in big digits with the minutes left. The student's card says present, the instructor's list shows it within 5 seconds, and the check-in notification is under the bell. |
| 22 | Anyone | In the sidebar choose Dark, then Light, then Auto. Make the window narrow, or open the site on a phone. Open any dialog. | The whole site changes colour at once. On a phone the pages are in a tab bar at the bottom, the rest under More; dialogs slide up from the bottom. |
| 23 | Instructor B | Free rooms: press Now, then 14-16; switch Tiles and Timeline; type a room number in the box. | Free rooms as tiles with a bar of their day; the timeline with every lesson, the chosen time as a band and a red line for now on today's day. |
| 24 | Student One, in two browsers | Log in as Student One in a normal window, then in a private window (or on a phone). In the first window open any page. | The private window says that the session on the other device has ended. The first window opens the login page: "You were signed out: this account was opened on another device." |
| 25 | Registrar | Press KZ, open Courses and News; press EN. Then Admin, **Translations**, tick Only missing, open a name and fill in its Kazakh text. Search for "Основы" in the top bar. | Course titles, teachers, departments, rooms and news change with the language, not only the buttons. The saved text shows on every page at once. The search finds Web Basics by its Russian title. |

More things to show:

- **Instructor conflict (FR-02):** as the registrar, open Courses and try to give CS150 to Test Instructor A. Also try to move CS201 to Mon 10:00-11:30. Both are rejected.
- **Warning about students:** as the registrar, move EN101 to Mon 10:00-11:00. A warning names Student One, and you must press "Save anyway". Student One's timetable then shows both courses in red.
- **Access by role:** as a student, change the address to `#/report`. You get "Access denied". The server refuses too: every address checks the role again.
- **Two people at once:** `TestLastSeatGoesToExactlyOneStudent` sends 20 students at the last seat in the same moment. Exactly one gets it.
- **One login per account:** `TestLoginsAtTheSameMomentLeaveOneSession` sends 10 logins to one account in the same moment. All of them work, one after another, and exactly one browser stays signed in.

## Data from WSP

WSP is the university's real portal. It has no public API, so data comes **one way only**. The site never connects to WSP and never sends anything there.

There are two ways in.

**1. The folder `data/wsp/`.** It is loaded together with the demo data: on the first start, after `make reset`, and after the reset button. **It is not in the repository**, because it holds real people's data.

| File | What is in it |
|---|---|
| `catalog.json` | The semester: every subject, every teacher and every lesson. |
| `students/<student id>.json` | One student's own lessons and official transcript. |
| `news.txt` | The text of the WSP news page. |
| `translations.json` | The names of the catalog and the news in English and Kazakh: `{"Базы данных": {"en": "Databases", "kk": "Деректер қоры"}}`. See [Three languages](#three-languages). |
| `password.txt` | The password of those students. The server makes it on the first load. |

Any file can be missing. `internal/api/testdata/wsp/` has a made-up example of each file.

**2. The WSP import page** (registrar). You paste text and press **Check**, which shows what would change and saves nothing, then **Import**. It takes schedule lines and the text of the news page. To refresh the news, open the news page in WSP, select the list, copy it and paste it here.

What happens to the data:

- Each subject becomes a course. WSP has many sections, and our `course` table has one weekly slot, so the lecture becomes the slot. All lessons are kept in `course_lesson`, and a student sees them in the course details.
- Each teacher becomes an instructor with no login.
- A student's own lessons decide the slot of that student's courses, and the running term becomes enrollments.
- The official transcript is shown exactly as WSP prints it. It is **not** counted again, because WSP has its own scale (A, A-, B+ and so on, with points). In the running term WSP shows the score so far, so no letter is worked out from it.
- News keeps the date from WSP. A second import adds no copies. The office can remove it, but not edit it.
- WSP posts some news once in each language, a minute or two apart. Such a set becomes one news item: the Russian one is kept, and the English and Kazakh ones become its translations.
- A teacher's or a student's name in Cyrillic gets its Latin spelling for the English page: Тестбекова Ә.Ғ. becomes Testbekova A.G. Russian and Kazakh show it as WSP writes it.

Real data showed some things the first design did not expect, so these rules changed:

| What we found | What changed |
|---|---|
| WSP has classes on Saturday and Sunday | Days are now Mon to Sun. The timetable shows the weekend only to students with weekend classes. |
| Real codes like `LAN11102` and `MNG1317E` | The code rule is now `^[A-Z]{2,4}[0-9]{3,5}[A-Z]?$`. |
| Codes with mistakes: `INFТ3141` has a Cyrillic Т, also `INFT4111.` and `ITMA 1001` | `normalizeWspCode` cleans them. |
| One teacher is written as `Тестбеков А.` and `Тестбеков А..` | `normalizeWspTeacher` makes one spelling, so there are no duplicates. |
| Date lines on the news page have non-breaking spaces and an icon | `cleanWspLine` removes them. |
| Hundreds of courses | Search on the Courses page. Alternatives are limited to 8, the same department first. |

A real student logs in with the student ID and the password from `password.txt`, and is **not** on the login page. Only that student can open the official transcript. Even the registrar is refused, because the office account of the demo has a public password. The office can still see the student's name, ID and current courses, so think before you put `students/` on a public server.

## Admin panel

The registrar's office has an Admin page with five parts: students, instructors, courses, accounts and translations.

- A new student or instructor gets an account at once. The login of a student is the student ID, the login of an instructor is the e-mail. The password must have at least 8 characters, and only its bcrypt hash is stored. These accounts are not on the login page.
- Changing an instructor's e-mail renames the login and ends the old session; that browser is told why.
- A course is added with its time, room, instructor and prerequisites. The instructor conflict rule (FR-02) is checked. A prerequisite cannot make a circle: if CS201 needs CS101, CS101 cannot need CS201.
- Nothing with history is deleted: not a student with enrollments or complaints, not an instructor who teaches, not a course with enrollments or one that another course needs. The message says what holds the record.
- A new password takes an account off the demo list and signs it out; the browser is told why.
- Translations lists every name the data uses (course titles, people, departments, buildings, rooms, news) with its English, Russian and Kazakh text, and marks the ones a page would show in another language. Only missing shows just those. An empty field shows the name as it is.
- Every change goes to the activity log.

## Attendance

The university's rule: a student may miss at most 30% of a course's contact hours, rounded down. The hours are nominal, hours a week times 15 weeks, not the real calendar. So 1.5 hours a week gives a limit of 6 hours, and 3 hours a week gives 13. A missed class counts its full length.

| Status | When |
|---|---|
| Within the limit | less than half of the limit is used |
| Half of the limit used | half or more |
| Over the limit | more than the limit |

Students see it on My grades and on their home page, instructors next to every student, and the office in Reports. The code is in `internal/api/attendance.go`.

## Retakes

A course finished with an F can be taken again. The retake is a new enrollment row with the next attempt number, so the failed attempt stays on the transcript. While the retake runs, the F still counts; when the retake is finished, only the new grade counts in the GPA and the old row is marked "Replaced by retake". A course is a passed prerequisite only with a passing score (60 or more), not with an F. The database allows one running attempt of a course at a time.

## Notifications

A student gets short messages from the server: a course to retake, an attendance warning, a reply to a complaint, an open check-in. Each one is stored as a kind and its parts, not as text, so the page writes it in English, Russian or Kazakh, whichever the student has chosen, even later.

| Kind | When | Parts |
|---|---|---|
| `retake` | The instructor publishes final grades and the course is an F. Before that, as a warning, when a saved grade puts the course at risk of a retake: the 1st attestation below half (under 15 of 30), 29.4 or less for the two attestations (no admission to the final), or 9.4 or less in the final. | course code and title; for a warning also the kind of warning, the points, and what the 2nd attestation must bring |
| `attendance` | A mark makes the student's status in a running course worse: half of the absence limit used, or over it. | course, missed hours, limit, status |
| `complaint` | The office saves a reply to the student's complaint, or later changes the reply or the status. | subject, status |
| `checkin` | The instructor opens a check-in of a course the student is Confirmed in. | course, closing time |

Rules:

- A notification is made in the same transaction as the action. If the action fails, there is no notification.
- Nothing is told twice. Publishing again has nothing new to publish. Each attendance status is told once per enrollment: more absences with the same status, or a mark corrected back and forth, do not repeat it; a retake is a new enrollment, so it is warned again. Saving the same answer to a complaint again tells nothing. Opening a check-in that is already open tells nobody again; a new window does.
- Everybody sees only their own notifications: the newest 50 and how many of all are unread. Marking one as read, or all of them, works only on one's own; another person's notification is "not found".
- A student without an account gets none, and the action still works. The notifications go with the account when it is deleted.
- Instructors and the office can call the same addresses. They get an empty list for now.

| Address | Who | What |
|---|---|---|
| `GET /api/notifications` | everybody signed in | own notifications, newest first, at most 50, and `unread` |
| `POST /api/notifications/read` | everybody signed in | marks all own notifications as read; with `{"id": 7}` only that one |

The code is in `internal/api/notifications.go`, and the actions that leave a notification are `publishGrades` and `setAttendance` in `instructors.go`, `answerComplaint` in `complaints.go`, and `openCheckin` and `closeCheckin` in `checkin.go`. The page is `web/js/views/notifications.js`; its `notificationText(item)` writes the text of one notification, so a bell in the top bar can use it too.

How to show it, starting from fresh data (Reset demo data):

1. Instructor A: Attendance, CS101, keep the newest class date and mark Test Student Two absent. Student Two had missed one class, so now 3 of 6 hours are missed: half of the limit.
2. Instructor A: Grades, CS101, type 45 for Test Student Two and Save, then Publish final grades.
3. Registrar: Complaints, open Student One's complaint, write a reply and Save.
4. Student Two: Notifications. A retake of CS101 and the attendance warning. Press RU or KZ: the same notifications in that language. Press Mark all as read.
5. Student One: Notifications. The reply to the complaint.

## Check-in by the student

The way KBTU does it: during class the instructor opens a short check-in and shows a 4-digit code, and the students in the room type the code to mark themselves present.

- The instructor opens it for an own course, for today in Almaty, for 2 to 30 minutes, 10 by default. The code is random. There is one check-in per course and day: opening it while it is open gives the same code back, and opening it after it closed starts a new window with a new code.
- Every Confirmed student of the course gets a `checkin` notification, and a Check in card appears on the student's home page.
- The code works only for a student who is Confirmed in the course, only while the window is open, and only on that day. The student is marked present for today in the same attendance table as the instructor's sheet, so the absence limit and the reports count it.
- A wrong code is counted. After 5 wrong codes that student has no more tries in this window, and the instructor marks the student by hand. Guessing a 4-digit code in 5 tries works 5 times in 10,000. A new window starts the tries again.
- Checking in twice is fine: the answer says the student had already checked in.
- Students never get the code from the server. Only the instructor's panel has it.
- Close ends the window now. Close and mark the rest absent also marks every Confirmed student without a mark for today as absent, which can bring an attendance notification. It works after the time ran out too.
- A check-in opens only while the lesson goes on: on the course's day in the term, from 10 minutes before the start until the end, and its window closes with the lesson at the latest. A lesson that is over, another day or a day outside the term has none; the panel then says when the lesson is. Past lessons are marked on the attendance sheet by hand.

| Address | Who | What |
|---|---|---|
| `POST /api/courses/{code}/checkin` | the course's instructor | opens today's check-in, `{"minutes": 10}` |
| `GET /api/courses/{code}/checkin` | the course's instructor | today's check-in and the Confirmed students, checked in or not |
| `POST /api/courses/{code}/checkin/close` | the course's instructor | closes it now; `{"mark_absent": true}` marks the rest absent |
| `GET /api/checkins/open` | student | the open check-ins of my courses, whether I checked in, tries left |
| `POST /api/checkins` | student | `{"course_code": "CS101", "code": "1234"}` marks me present |

The code is in `internal/api/checkin.go`, with the tables `checkin_session` and `checkin_attempt`. The pages are `web/js/views/checkin.js`: the card on the student's home page and the panel on the instructor's attendance page, which shows the code in big digits and refreshes the list every 5 seconds while the window is open.

How to show it, starting from fresh data (Reset demo data). The instructor and the student need two browsers, or a normal and a private window, because one browser keeps one session. A check-in opens only during the lesson, so first the registrar moves CS101 to today, from a few minutes ago to an hour ahead (Courses, change the time).

1. Instructor A: Attendance, CS101, Open check-in. The code appears in big digits with the minutes left.
2. Student One: Home. There is a Check in card for CS101. Type a wrong code: "Wrong code. Tries left: 4." Type the right code: "You are marked present."
3. Instructor A: within 5 seconds Student One is "Checked in".
4. Instructor A: Close and mark the rest absent, and confirm. Student Two is absent for today, and Student Two's Notifications have the check-in and the attendance warning.

## Free rooms and teachers

Instructors and the office can ask which rooms are free on a day and time, and see any instructor's week: where the instructor is now and what comes next. The answers come from the real WSP lessons in `course_lesson`; a course made in this portal uses its own weekly slot. Online classes and sport halls are left out. Students do not get these pages.

Since week 13 the page shows the whole day at once, from one call, `GET /api/rooms/day?day=Thu` (`internal/api/roomday.go`): every room with its lessons of that day, earliest first, and its building, taken from the room name ("203 (Корпус №2, ...)"). The day and the time are buttons (Now, 08-10, 10-12 and so on, or a custom time), and the answer comes two ways:

- **Tiles:** the rooms that are free in the chosen time, by building, each with a bar of its whole day and the time it stays free until.
- **Timeline:** every room against the hours, lessons as blocks, the chosen time as a band (a lesson inside it is orange), and a red line for now when the day is today.

A box finds a room by its name in both. Only the day is loaded from the server; changing the time is counted in the page, so it is instant.

## Med center

Students book an appointment at the university medical center online. The students are the patients, and the registrar's office works as the front desk, so there is no new role.

The demo has four made-up specialists: a general practitioner, a dentist, a psychologist and a nurse. Each one has other days and hours, and a visit takes 15 to 45 minutes.

- **Student**, page Med center: choose a specialist, then a day, then a free time. The reason is optional. Below are My appointments, the upcoming ones and the past ones, with Cancel.
- **Registrar**, page Med center: the appointments of one day (today at first), of all specialists or one, with Mark done and Cancel. With one specialist chosen, the page also lists the free times of that day, for a student who asks at the window.

The rules, checked by the server. Each refusal has its own message, in all three languages.

- A time is in the future and at most 14 days ahead: the last day is today + 14 days.
- It is on a working day of the specialist, inside the working hours, and on the grid of the visit length. The dentist starts at 10:00 with 30 minutes, so 10:30 is a time and 10:15 is not.
- Nobody else has booked it, and the student has no other appointment at that time, with anybody. Visits of different lengths can overlap without starting together, and that counts too.
- A student holds at most one booked appointment with each specialist and at most 3 in all. A visit whose time has passed does not count any more, even before the desk marks it done.
- A student cancels their own appointment until it starts, also one booked a minute ago for the next free time. Later only the desk can, and the desk can cancel any booked appointment.
- Only the desk marks an appointment done, and only once it has started. What the desk does goes to the activity log.
- In the list of slots, a slot that has started is past, not free. A day off, or a day too far ahead, has no slots and says why.

**Times.** Every time is Almaty time (UTC+5). The API takes and gives it as text in one form, `YYYY-MM-DDTHH:MM`, for example `2026-11-27T10:30`. The page sends back exactly what the list of slots gave it, so the time zone of a computer cannot move an appointment. The database keeps the real moment in a `TIMESTAMPTZ`.

| Address | Who | What |
|---|---|---|
| `GET /api/med/specialists` | everybody | The specialists with their days, hours and visit length. |
| `GET /api/med/slots?specialist=2&date=2026-11-27` | student, registrar | The slots of a day: free, taken or past, and "mine" where the student is busy already. Without a date: today. |
| `GET /api/med/appointments` | student, registrar | A student gets their own appointments. The office gets all of them, `?date=` and `?specialist=` filter them. |
| `POST /api/med/appointments` | student | Books `{"specialist_id": 2, "starts_at": "2026-11-27T10:30", "reason": "..."}`. |
| `POST /api/med/appointments/{id}/cancel` | student, registrar | Cancels a booked appointment. |
| `POST /api/med/appointments/{id}/done` | registrar | Marks a booked appointment done. |

The database keeps the rules too. A partial unique index allows one booked appointment per specialist and start time, another one per student and start time; a cancelled appointment frees its time. CHECKs allow only Booked, Cancelled and Done, and a reason of at most 300 characters. Deleting a student deletes their appointments.

The demo data counts its appointments from the day of the reset: Test Student One sees the general practitioner on the next working day at 10:00 and the psychologist on the next Tuesday or Thursday at 15:00, and Test Student Two saw the nurse today at 08:30, which the desk has not marked yet.

The code is in `internal/api/medcenter.go`, `web/js/views/medcenter.js` and `web/css/medcenter.css`, the tests in `internal/api/medcenter_test.go`. The tables are new: a database from before needs the Reset demo data button or `make reset` once.

## Three languages

English, Russian and Kazakh. The pages pass English texts to `t()` in `web/js/i18n.js`; `web/js/i18n-ru.js` holds the Russian texts and `web/js/i18n-kk.js` the Kazakh ones. The page sends the language in the `X-Language` header, and the server translates its messages in `internal/api/i18n.go` with the catalogs in `i18n_catalog.go` and `i18n_catalog_kk.go`. A Kazakh message names its parts `%[1]s`, `%[2]s`, because Kazakh often puts them in another order than English. Tests read the code and fail when a text has no translation in either language, so the languages cannot drift apart.

Names in the data follow the switch too: course titles, teachers and students, departments, rooms, news and the specialists of the med center. The tables keep a name as it was entered or imported, and the table `translation` gives it in the other languages, one row per name and language. The server reads that table once and keeps it in memory; every answer goes through `translate` in `internal/api/names.go`, which looks at the fields tagged `i18n:"name"` or `i18n:"room"` and puts in the text of the page's language. A handler only reads the data, and a new page gets translated names by tagging its fields. A room is translated whole, or else by its building: "414 (Корпус №2, ул.Казыбек би 168Б)" needs one translation of the building for all its rooms. Messages that name a course or a person (a missing prerequisite, an instructor conflict), the CSV files, the search and the course titles in notifications use the same table. Without the `X-Language` header, as with curl, names come as they are stored.

The made-up names of the demo have their Russian and Kazakh texts in `seed.sql`. The real catalog is in Russian; its English and Kazakh names come from `data/wsp/translations.json` (326 course titles, the 11 schools, the named rooms and sport halls, the buildings and the news). Those translations are machine-made, so a person who knows the official names should check them; the office can correct any of them on the Translations tab, and the page shows the change at once. An admin form is filled from translated rows, so when it sends a translation back unchanged, the stored name stays (`keepStored`).

Two Kazakh bugs were fixed in week 13. Dates came out as "2026 M11 19" in browsers that do not know the Kazakh month names, so the page writes Kazakh dates itself (`UI.kazakhMonths` in `ui.js`): "2026 ж. 19 қараша". And a note of the WSP import with a name like "Test I." was cut in two at the initial and stayed in English; now the longest run of pieces that the catalog knows is translated as one message (`translateSentences` in `i18n.go`).

## Interface

In week 13 the interface was made anew in the spirit of Apple's own apps. The rules of the look are in `web/css/styles.css`, the parts that move in `web/js/ui.js` and `web/js/app.js`:

- **Shell.** A sidebar with an icon for every page and a highlight that slides to the chosen one; a top bar that turns translucent when the page scrolls under it, and shows the page's title when the large title scrolls away. On a phone the sidebar becomes a drawer and the first four pages sit in a tab bar at the bottom, with More for the rest.
- **One set of colours.** Every colour is a token: the system blue, green, orange and red, and greys with transparency. The dark theme changes only the tokens. Light, Dark or Auto (follows the system) is chosen in the sidebar and remembered.
- **Motion.** A new page fades the old one out and rises in part by part; table rows follow one after another; the big numbers count up; dialogs open as sheets (from the bottom on a phone) over a blurred page; messages drop from the top like phone notifications; the language, theme and tab switches have a thumb that glides. A thin blue line shows loading, and a shimmering outline of the page appears when the server is slow. Motion uses only transform and opacity, and stops completely for people who switch on Reduce motion in their system.
- **Clear information.** Large titles with the date or a short explanation under them, cards with coloured symbols, statuses as coloured capsules, numbers in a rounded font. The login page has the demo accounts as a list with initials. Attendance has a ring that fills up to the limit, and the course catalog a bar of the free seats.
- **Updating in place.** When an action changes the page (enrolling, saving a grade, booking, a tab or a filter), the page is not drawn anew: `UI.morph` compares the new HTML with the page and changes only the elements that differ. A number counts to its new value and lights up, a new row rises in, everything else stays the same element, so nothing flickers and the scroll and the focus stay. The views did not change for this: `app.js` makes their own `container.innerHTML = ...` update in place while the same page is drawn again.
- **More motion.** A new page slides in from the side it comes from (further down the menu from the right, back up from the left); the parts of a long page rise in as they scroll into view; cards lean toward the pointer with a light that follows it; buttons show a spinner while the server works; the theme spreads as a circle from the button, and a new language cross-fades; in free rooms the blocks glide to their new places when the day or the time changes; messages draw their check mark and show the time left.
- **Always full motion.** The team chose full motion for everybody, so the site moves the same way also when the system's Reduce motion is on (`UI.reducedMotion` in `ui.js` is the one place to change that).
- **Sorting.** Every column of every table sorts in three presses: the first from the largest down, the second from the smallest up, the third back to the order the page gave. Days sort by the week, times by the clock, numbers as numbers, dates by the real moment, words by the alphabet of the chosen language, empty cells last. The rows glide to their places, and the order stays when the page is updated in place (`UI.enhanceTables` in `ui.js`).
- **Fits every screen.** Nothing has to be scrolled sideways. A table that does not fit its box becomes one card per row, with its headers as chips on top that still sort; switches wrap onto a second line; the timeline of free rooms fits any width; on a phone the week of a student is a list by day. `layout_test.go` checks this in a real browser.

## Export and import

### Files for Excel

These pages have a button **Export to Excel (CSV)**:

| File | Page | Who may download it | Address |
|---|---|---|---|
| Course catalog | Courses | everybody | `GET /api/export/courses` |
| Enrollments, with the filters of the search | Enrollments | registrar | `GET /api/export/enrollments?student=&course=` |
| Free seats | Reports | registrar | `GET /api/export/free-seats` |
| Students at risk of the absence limit | Reports | registrar | `GET /api/export/attendance-risk` |
| One course's roster with score and attendance | My courses, Grades | the course's instructor | `GET /api/export/courses/{code}/roster` |
| Transcript | Transcript, Transcripts | the student, and the registrar as on the page: not the official record of a real student | `GET /api/export/students/{id}/transcript` |

Excel in Kazakhstan and Russia opens a CSV file at once only in its own format, so the files are written for it:

- UTF-8 with a byte order mark, so Russian and Kazakh letters stay readable;
- `;` between the columns, because the comma is the decimal separator there, and numbers with a decimal comma: 4,5 hours, not 4.5, which Excel there turns into the date 4 May;
- CRLF at the end of lines, and quoting by RFC 4180 (`encoding/csv`): a cell with `;`, `"` or a line break is put in quotes, and a `"` inside is doubled;
- the column names, days and statuses in the language of the page, through the server catalogs;
- a name with the date, for example `courses-2026-11-26.csv`.

The page downloads a file with `Api.download` in `api.js`: `fetch` with the `X-Language` header, then a Blob and a temporary `<a download>`. A refused file shows the server's message, like any other refusal. The code is in `internal/api/export.go`.

### Import of students and instructors

The Admin page has **Import from a file** on the Students and the Instructors tabs. It works like the WSP import:

1. Choose a `.csv` file or paste its text. **Download a sample** gives a file with the right columns.
2. **Check** shows every row as new or skipped, with the reason, and saves nothing.
3. **Import** creates the people and their accounts.

| File | Columns |
|---|---|
| Students | `student_id`, `full_name`, `email`, `password` |
| Instructors | `full_name`, `email`, `department`, `password` |

- The first line names the columns, in any order and any case; other columns are ignored. The separator comes from that line: `;` or `,`, or a tab when cells are copied from Excel. A byte order mark is removed.
- Every row is checked like the admin form checks one person: the student ID, the name, the e-mail, the department, a password of 8 to 72 bytes. A bad row is skipped with the message the form would show, and the other rows go on.
- A row is also skipped when an earlier row of the file has the same student ID or e-mail, or when the site already has that student, e-mail or login.
- At most 500 rows in one file.
- Check runs everything in a transaction and rolls it back. Import saves every row in its own savepoint, so a row the database refuses does not stop the rest, and writes one line to the activity log, for example "Import students: 12 rows: 10 created, 2 skipped".
- bcrypt is slow on purpose, so Check does not hash the passwords at all, and Import hashes them on all processors at once. 500 students took 5.3 s on the computer of the measurements below; one hash takes about 62 ms there, so one after another it would be about 31 s.
- On Russian Windows, Excel saves a plain "CSV" in Windows-1251, not UTF-8. The page reads such a file correctly too.

Addresses, for the registrar only: `POST /api/admin/import/students` and `POST /api/admin/import/instructors` with `{"csv": "...", "dry_run": true}`, and `GET /api/admin/import/sample/students` and `GET /api/admin/import/sample/instructors` for the samples. The code is in `internal/api/import.go`.

## Optimization

**Caching.** Three layers keep the browser from fetching the same things again:

- The page files are named with their version in `index.html` (`css/styles.css?v=1a2b3c4d5e6f`), and a versioned address is kept by the browser for a year (`Cache-Control: immutable`). A reload asks only for `index.html`, about 1 KB; a new version of the program has new addresses, so nobody gets an old file.
- Every data answer has an ETag, a hash of the answer. When the browser asks again and nothing changed, the answer is 304 with no body (`writeJSONWithTag` in `server.go`).
- The page keeps the answers of the last 30 seconds (`request` in `api.js`). Switching tabs or pages and coming back draws at once without asking the server; any change forgets them, so the page never shows data older than the person's own last action. The bell and the check-in are always asked fresh.


Every change was measured before and after on the same computer, with the load test in `internal/api/load_test.go`. It adds a whole faculty to the demo data: 400 courses with 2400 lessons, 3000 students with accounts, 18000 enrollments and 120000 attendance marks. Then it sends 30 requests to each address, one after another, and counts the bytes of the answer on the wire (the client accepts gzip, as browsers do) and the SQL statements of one request:

```
UMS_LOAD=1 UMS_TEST_DATABASE_URL=... go test -run TestLoadTimes -count=1 -v ./internal/api
```

What changed:

- **gzip.** A text answer over 1 KB is compressed for a client that accepts gzip (`gzipResponses` in `server.go`). An answer without a body (304), an answer that is compressed already and a HEAD request pass as they are. A CSV download is compressed on the way and arrives byte for byte, with its name.
- **The page files.** They are built into the program and cannot change while it runs, so at start every file gets an ETag, a hash of its content, and every text file over 1 KB is compressed once. With `Cache-Control: no-cache` the browser asks each time and gets `304 Not Modified` with no body while its copy is current.
- **Indexes** in `schema.sql`, each for a query that needed it:
  - `attendance_absent`, only the missed classes: the report of students at risk reads these 6000 rows, not all 120000 marks;
  - `course_instructor`: an instructor's courses, for the FR-02 check, the instructor's pages and the course counts of the admin panel;
  - `course_lesson_instructor`: an instructor's week;
  - `news_date`: news by date; the search reads the newest first and stops at its limit.
- **Queries in a loop**, each replaced by one or two queries:
  - an instructor's courses asked 2 queries per course (the roster and the attendance), now 2 in all;
  - the warning about students when a course moves asked a query per student;
  - the alternatives after a refused enrollment asked 3 queries per course;
  - the report of students at risk joined every mark of the term, now only the missed classes;
  - a student's schedule read the whole catalog to find its own courses.

  Tests in `optimize_test.go` compare the new queries with the old loops on the same data.

Not added, after looking at the plans: an index on enrollments by student, because the unique key (`student_id`, `course_code`, `attempt`) starts with `student_id` and the plans already use it; an index on lessons by room and day, because the free rooms page lists every room of the week and so reads all lessons anyway; an index for the order of the news page, because PostgreSQL sorts 300 news in a fraction of a millisecond and did not use it.

Measured on an Apple M2 (8 cores, 8 GB) with PostgreSQL 16 in Docker. Each number is the median of 30 requests; the test ran 4 times on each version, one after the other, and the table has the median of the 4 runs. Other programs shared the computer, so a difference under half a millisecond is noise.

| Address | Before, ms | After, ms | Bytes before | Bytes after | SQL before | SQL after |
|---|---|---|---|---|---|---|
| Course catalog | 8.66 | 9.04 | 101 491 | 6 577 | 2 | 2 |
| Student: my schedule | 8.09 | 0.95 | 1 145 | 376 | 3 | 3 |
| Student: grades and attendance | 0.71 | 0.65 | 879 | 879 | 2 | 2 |
| Student: transcript | 0.92 | 0.92 | 533 | 533 | 4 | 4 |
| News | 1.72 | 1.94 | 133 322 | 4 007 | 3 | 3 |
| Enrollment refused, with alternatives | 14.41 | 9.64 | 2 150 | 487 | 46 | 13 |
| Instructor: my courses | 18.02 | 10.50 | 107 061 | 4 819 | 26 | 4 |
| Instructor: roster | 2.37 | 2.50 | 12 398 | 760 | 3 | 3 |
| Instructor: attendance sheet | 1.68 | 1.87 | 4 184 | 442 | 4 | 4 |
| Free rooms | 3.13 | 2.95 | 6 641 | 470 | 2 | 2 |
| Instructor's week | 1.04 | 0.94 | 7 439 | 744 | 3 | 3 |
| Search | 2.76 | 2.42 | 17 454 | 1 519 | 5 | 5 |
| Enrollments of one course | 1.02 | 1.04 | 8 232 | 626 | 2 | 2 |
| All enrollments (18000 rows) | 69.20 | 74.43 | 3 399 577 | 173 361 | 2 | 2 |
| Free seats report | 4.38 | 4.47 | 40 262 | 2 624 | 2 | 2 |
| Attendance report | 65.76 | 12.08 | 387 011 | 13 060 | 2 | 2 |
| Time change that warns about students | 17.50 | 2.04 | 931 | 931 | 43 | 6 |
| Admin: students | 20.33 | 20.34 | 463 390 | 25 067 | 2 | 2 |
| Admin: instructors | 2.34 | 0.99 | 9 365 | 827 | 2 | 2 |
| Page files, first visit | 1.60 | 1.03 | 196 161 | 61 006 | | |
| Page files, visit again | 0.96 | 0.97 | 196 161 | 0 | | |

The page files are 20 before and 22 after (`files.js` and `files.css` are new). On the second visit all 22 answered 304.

The new addresses, measured the same way:

| Address | ms | Bytes |
|---|---|---|
| Export: course catalog | 8.52 | 5 203 |
| Export: all enrollments | 68.11 | 95 942 |
| Export: free seats | 4.65 | 2 216 |
| Export: students at risk | 10.91 | 10 944 |
| Export: roster | 1.84 | 503 |
| Export: transcript | 0.87 | 311 |
| Import check, 500 students (2006 SQL statements) | 298.51 | 4 144 |
| Import of 500 students, bcrypt cost 10 | 5 345 | |

What did not get better:

- The network of this test costs nothing, so a compressed answer is not faster here: the catalog took 8.7 ms before and 9.0 ms after, and the list of all 18000 enrollments 5 ms more, because compressing 3.4 MB takes time. What gzip saves is bytes: the catalog is 15 times smaller, all enrollments 20 times. That helps on a slow connection, which this test does not have.
- The admin's student list, the free seats report, the news and the roster take the same time as before; only their bytes went down.
- The first version of an instructor's courses used one query with a list of courses (`e.course_code = ANY($1)`). It measured slower than the old loop (15.3 ms against 13.3 ms in a separate check), because PostgreSQL plans a query with a list parameter again on every call, and in the load test the roster of one course went from about 2 ms to about 7 ms. The final version asks by instructor (`co.instructor_id = $1`) and keeps the old query for one course.
- Mixed load, 8 browsers at once for 3 s: 621 requests per second before and 823 after (medians of 4 runs; before 425 to 729, after 720 to 884). The computer was shared, so this is a rough number.

## Files

| File | What it does |
|---|---|
| `main.go` | Starts the server. Flags: `-addr`, `-db`, `-reset`, `-demo`, `-wsp`. |
| `internal/db/schema.sql` | All tables and constraints. |
| `internal/db/seed.sql` | The demo data. |
| `internal/api/server.go` | Addresses of the API, errors, security headers, gzip, the page files with ETags. |
| `internal/api/auth.go` | Login, sessions, roles. |
| `internal/api/rules.go` | The business rules from `js/api.js`. |
| `internal/api/grading.go` | Grades as in the syllabus: the parts, the letter scale, the GPA points and the rules that make an F. |
| `internal/api/names.go` | Names in three languages: the translation table in memory, the translation of every answer by its `i18n` tags, the Latin spelling of Cyrillic names. |
| `internal/api/translations.go` | The Translations tab of the admin panel. |
| `internal/api/students.go` | Courses, preview and enrollment. |
| `internal/api/instructors.go` | Rosters, attendance, grades, publishing grades. |
| `internal/api/registrar.go` | Search, cancellation, course changes, report, log. |
| `internal/api/complaints.go` | Complaints. |
| `internal/api/news.go` | News. |
| `internal/api/transcript.go` | Transcripts. |
| `internal/api/wsp.go` | Import of schedule lines. |
| `internal/api/wspnews.go` | Import of the news page. |
| `internal/api/wspfolder.go` | Loading the `data/wsp` folder. |
| `internal/api/admin.go` | The admin panel. |
| `internal/api/attendance.go` | The absence limit and the report of students at risk. |
| `internal/api/search.go` | One search for courses, instructors, news and students. |
| `internal/api/export.go` | CSV files for Excel: the writer, the files and the import samples. |
| `internal/api/import.go` | Import of students and instructors from a CSV file. |
| `internal/api/rooms.go` | Free rooms and instructors' weeks. |
| `internal/api/roomday.go` | The rooms of one day with their lessons, for the tiles and the timeline of free rooms. |
| `internal/api/notifications.go` | Notifications: the list, marking as read, and the helpers that the other actions use to leave one. |
| `internal/api/checkin.go` | The check-in by the student: opening, closing, the open check-ins of a student, checking in with the code. |
| `internal/api/medcenter.go` | The med center: specialists, free slots, booking, cancel and Done. |
| `internal/api/i18n.go`, `i18n_catalog.go`, `i18n_catalog_kk.go` | Russian and Kazakh messages of the server. |
| `web/` | The pages: HTML, CSS and JavaScript. They are built into the Go program. |
| `web/js/api.js` | Calls the server. Names and results are the same as before. `Api.download` saves a file. |
| `web/js/files.js`, `web/css/files.css` | The export button and the reading of a chosen CSV file, with their few styles. |
| `web/css/styles.css` | The look: colour tokens with the dark theme, the shell, the parts of the pages and the motion. |
| `web/js/ui.js` | Helpers of the pages: icons, sheets, banners, sliding switches, motion, the theme, dates in Kazakh. |
| `web/js/app.js` | The shell: sidebar, top bar, tab bar on phones, the notifications bell and the change of pages. |
| `web/js/views/` | One file for each part of the site, also `home.js`, `search.js`, `rooms.js` and `admin.js`. |
| `web/js/views/notifications.js` | The Notifications page, and `notificationText(item)`, which writes a notification in the chosen language. |
| `web/js/views/checkin.js` | The Check in card on the student's home page and the check-in panel on the instructor's attendance page. |
| `web/css/notify.css` | The few styles of these two: the big code, the cards, the colours of the kinds. |
| `web/js/views/medcenter.js` | The Med center pages of students and of the registrar's office. |
| `web/css/medcenter.css` | The few styles of the med center: the cards, the days and the slots. |
| `web/js/i18n.js`, `web/js/i18n-ru.js`, `web/js/i18n-kk.js` | The language switch, the Russian and the Kazakh texts. |
| `deploy/` | Docker files and `demo.sh`, which puts the site on a server. |

## How one action flows through the code: enrolling

1. The student presses **Enroll**. `openEnrollDialog()` in `views/student.js` calls `Api.getEnrollmentPreview()`, which is now a `GET` to the server, and shows the course details (FR-03).
2. The student presses **Confirm**. `confirmEnroll()` calls `Api.enroll(studentId, courseCode)`, which sends `POST /api/enrollments`.
3. The server finds the session from the cookie and checks the role. Then `enroll()` in `students.go` starts a transaction.
4. It locks the student row and the course row with `FOR UPDATE`, always in this order, so two requests cannot wait for each other forever.
5. It runs the checks: `checkNoDuplicate`, `checkPrerequisites`, `checkFreeSeats` and `checkTimeConflict`.
6. **If a check fails**, the transaction rolls back and nothing has changed. The server answers 409 with the reasons and alternatives, and the page shows them.
7. **If all checks pass**, the row is saved and the transaction commits. The page shows a green message and draws itself again.

The rule for all pages is the same as before: **pages call only `Api` functions.**

## Where each rule is

All of these are in `internal/api/rules.go`, unless the table says otherwise.

| Rule | Function |
|---|---|
| FR-01 time conflict | `checkTimeConflict`, `slotsOverlap` |
| FR-02 instructor conflict | `checkInstructorConflict` |
| FR-03 details before confirming | `getEnrollmentPreview` in `students.go` |
| BR-01 prerequisites | `findMissingPrerequisites`, `checkPrerequisites` |
| Free seats | `checkFreeSeats` |
| No duplicate enrollment | `checkNoDuplicate` |
| Validation | `requireText`, `validateStudentID`, `validateScore`, `validateTimeSlot`, `validateSeats` |
| Atomic enrollment | `enroll` in `students.go`: a real transaction |
| Access by role | `requireRole`, `requireOwnStudentData`, `requireOwnCourse`, `requireOwnRosterEnrollment` |
| Alternatives | `findAlternatives` |
| A reply before Resolved | `answerComplaint` in `complaints.go`, and a `CHECK` in the table |
| Med center booking | `checkMedWindow`, `checkMedSlotTime`, `checkMedLimits`, `checkMedSlotFree`, `checkMedStudentFree` in `medcenter.go`, and two unique indexes |

## Tables

| Table | Keys | Notes |
|---|---|---|
| `student` | PK `student_id` | |
| `instructor` | PK `instructor_id` | |
| `course` | PK `course_code`, FK `instructor_id` | One weekly slot, used by the rules. |
| `course_lesson` | PK `lesson_id`, FKs `course_code`, `instructor_id` | All lessons from WSP. |
| `prerequisite` | PK (`course_code`, `required_course_code`) | CHECK that they differ. |
| `enrollment` | PK `enrollment_id`, FKs `student_id`, `course_code` | `attempt` counts retakes. UNIQUE (`student_id`, `course_code`, `attempt`), and one running attempt at a time. |
| `complaint` | PK `complaint_id`, FK `student_id`, optional FK `course_code` | CHECK that Resolved has a reply. |
| `attendance` | PK (`enrollment_id`, `class_date`) | |
| `grade` | PK `enrollment_id` | `attestation1` and `attestation2` 0-30, `final_exam` 0-40, `score` their sum (kept by the database), `letter` fixed when the grades are published. CHECK of every range and of the letters A to F. |
| `registrar_log` | PK `log_id` | |
| `user_account` | PK `login` | Only a password hash. `is_demo` marks accounts for the login page. |
| `session` | PK `token_hash`, FK `login` | Only a hash of the token. UNIQUE `login`: one session per account. |
| `ended_session` | PK `token_hash` | Why the server ended a session (another login, a new password, a new login, a deleted account), kept until it would have expired. CHECK the reason is one of the four. |
| `news` | PK `news_id`, optional FK `course_code` | `source` is Portal or WSP; `audience` is All, Students or Instructors. |
| `wsp_record` | PK `student_id` | Totals of the official transcript. |
| `wsp_term` | PK (`student_id`, `term_no`) | Totals of a term. Empty while the term runs. |
| `wsp_term_course` | PK (`student_id`, `term_no`, `position`) | One course of a term. |
| `wsp_import` | PK `import_id` | Import history. |
| `notification` | PK `notification_id`, FK `login` | `kind` and `params` (JSONB), not the text. `read_at` empty means unread. Deleted with the account, renamed with the login. |
| `checkin_session` | PK `checkin_id`, FKs `course_code`, `opened_by` | UNIQUE (`course_code`, `class_date`): one check-in per course and day. CHECK the code is 4 digits. |
| `checkin_attempt` | PK (`checkin_id`, `student_id`) | Wrong codes of a student in the current window, 5 at most. |
| `med_specialist` | PK `specialist_id` | Working days (an array such as `{Mon,Wed,Fri}`), hours and the length of a visit, 20 minutes by default. |
| `med_appointment` | PK `appointment_id`, FKs `specialist_id`, `student_id` | `starts_at` is a `TIMESTAMPTZ`. Status Booked, Cancelled or Done, reason at most 300 characters. One Booked per specialist and time, one per student and time. Deleting a student deletes their appointments. |
| `translation` | PK (`source`, `lang`) | A name of the data (`source`) in English, Russian or Kazakh. CHECK the language is one of the three and the texts are not empty. The key is the text itself, so a title that two courses share is translated once. |

The rules that protect the data are also constraints in the tables, so even a bug in the Go code cannot break them. `TestDatabaseRefusesBadRows` proves this.

## Tests

```
docker compose up -d db
go test -race -count=1 ./...
```

Tests use their own database, `project_ums_test`, and never touch the site's data. All data in the tests is made up. Without a database they are skipped.

| File | What it checks |
|---|---|
| `api_test.go` | All 33 checks of the old `tests.js`. The expected messages stayed the same, which shows the rules moved unchanged. |
| `rules_test.go` | Rules alone: boundaries of slots, validators, the WSP line format. |
| `grading_test.go` | Grades as in the syllabus: every boundary of the letter scale, the GPA points, the three rules of an F, the parts one by one, publishing, absences, the pages. |
| `features_test.go` | Complaints, news, transcript, publishing grades, schedule import. |
| `wspdata_test.go` | The WSP folder, the official transcript, real accounts, news import, the database rules of the new tables. |
| `week12_test.go` | Week 12: attendance, retakes, news for the right people, the admin panel, search, free rooms, the Russian answers. |
| `medcenter_test.go` | The med center: the slots of a day (free, taken, past, days off, 14 days ahead), booking and every refusal, overlapping visits, the limits, cancelling until 1 hour before, Done, roles, filters, Russian and Kazakh answers, the database rules and the demo data. |
| `i18n_test.go` | Every message of the server has a Russian and a Kazakh text, comes back translated in both, and no Kazakh text is English left as it was. A message with an initial ("Test I.") is not broken in two. |
| `roomday_test.go` | The day of rooms: lessons per room, earliest first; online and sport rooms left out; buildings; the rules. |
| `schema_test.go` | A database made by an older version is noticed by its missing tables, so the demo data is loaded again at start. |
| `web/i18n_test.go` | Every text of the pages has a Russian and a Kazakh text with the same `{placeholders}`, and no Kazakh text is English left as it was. |
| `security_test.go` | Sessions, cookies, forged requests, SQL injection, database constraints, many people at once. |
| `session_test.go` | One login per account: a second login ends the first session, with the reason; 10 logins at the same moment leave one session; the database refuses a second one; the office's new password, new login and deletion give their reasons; reasons survive the reset, expire and are translated. |
| `session_browser_test.go` | In Chrome: two tabs follow each other's login and logout; a login on another device opens the login page with the reason, on the next click and on the check; the next account of another role gets no "Access denied". Skipped without Chrome or with `-short`. |
| `export_test.go` | The CSV format (byte order mark, `;`, quotes, line breaks, Cyrillic, decimal comma, formulas), every file in three languages, who may download what. |
| `import_test.go` | Import: a check changes nothing, separators, byte order mark, any order of columns, every reason to skip a row, duplicates, the limit of 500 rows, languages, access. |
| `optimize_test.go` | gzip, ETag and 304 of the page files, and the new queries against the old loops. |
| `layout_test.go` | In a real browser (Chrome, through chromedp): every page of every role, in three languages, at 1280, 1024 (the narrow sidebar), 820 and 390 px. No page scrolls sideways, nothing spills out of its box, is cut or sticks out, no placeholder is cut; the Kazakh pages have no English the Russian ones have not. Skipped without Chrome or with `-short`. |
| `cache_test.go` | Versioned page files kept for a year; ETag and 304 for unchanged data, a new tag after a change; tags differ by person. |
| `load_test.go` | The load test of [Optimization](#optimization). It runs only with `UMS_LOAD=1`. |
| `notifications_test.go` | Week 13: each kind of notification comes once, at the right moment and never for the same status twice; reading and marking only one's own. |
| `checkin_test.go` | Week 13: opening and closing a check-in, marking the rest absent, every refusal, the 5 tries (also sent all at once), roles, a clock that moves. |
| `names_test.go` | Names in three languages: the walk through every shape of an answer, rooms by their building, the Latin spelling, the catalog, grades, news and the registrar's lists in each language, names inside refusals, notifications and CSV files, admin forms that keep the stored name, the Translations tab and its roles, `translations.json` from the WSP folder, the search in any language, WSP news posted in three languages. |

## One login per account

One account can be open in one place only. `session.login` is UNIQUE, so even the database refuses a second session of an account.

- A login on another device ends the session there. The person who logs in is told: "This account was open on another device. The session there has ended."
- On the old device, the next click opens the login page with the reason: "You were signed out: this account was opened on another device." Without a click it shows within 15 seconds, or as soon as the tab is looked at again: the page asks the server who is signed in then.
- The office ends sessions too, and the browser hears why: a new password, a new login (the e-mail of an instructor), a deleted account. The reasons are kept in `ended_session` until the old session would have expired, also through Reset demo data.
- Tabs of one browser share the session. A login or a logout in one tab is followed by the others at once ("You logged out in another tab."), through a BroadcastChannel.
- Logins to one account at the same moment take turns (the account row is locked), so exactly one of them stays signed in.

The code is in `internal/api/auth.go` (`startSession`, `endSessions`, `currentUser`) and `web/js/auth.js`.

How to show it: open the site in a normal and a private window, or on a phone, and log in to the same account in both. The first window shows the login page with the reason on its next click.

Bugs fixed on the way:

- Logging in to another account in the same browser left the first session valid for 12 hours.
- A login or a logout in one tab was not seen by the other tabs: they showed the old person and, for up to 30 seconds, the pages they remembered.
- After a session ended, an account of another role that logged in was greeted with "Access denied" for the page left in the address.
- When a session ended, an open dialog or the notifications list stayed over the login page; a logout drew the login page twice.

## Grades

Grades follow the syllabus of the university (KBTU, CSCI3237 Introduction to Machine Learning, Fall 2026). The same parts work for every course.

- A course has two attestations of 30 points each (weeks 1-8 and 9-15) and a final exam of 40: 100 points in all.
- The letter comes from the total, rounded to a whole number: A 95-100, A- 90-94, B+ 85-89, B 80-84, B- 75-79, C+ 70-74, C 65-69, C- 60-64, D+ 55-59, D 50-54, F 0-49. The GPA counts A as 4, A- 3.67, B+ 3.33, B 3, B- 2.67, C+ 2.33, C 2, C- 1.67, D+ 1.33, D 1 and F 0.
- Whatever the points, a course is an F when the student missed more than 30% of its hours, got 29.4 points or less for the two attestations (then there is no admission to the final exam), or got 9.4 points or less in the final. A final missed without a good reason is entered as 0.
- The instructor types the parts; the total and the letter follow at once, and the final field locks for a student who is not admitted. The server checks everything again (`internal/api/grading.go`). A comma works as the decimal point too.
- Publishing fixes the letter of everybody whose result is known: the final is in, or a rule made the course an F. An admitted student without the final stays enrolled. An F brings a retake notification, and only D or better counts as a passed prerequisite.
- The student is warned early, before anything is published: with less than half of the 1st attestation the student gets a notification with the points the 2nd attestation must bring for the admission ("Retake risk in CS101: 12 of 30... at least 17.5 in the 2nd attestation"), and the grades page shows the same. No admission, or a final of 9.4 or less, is told at once too. Each warning comes once per course, also after a grade is corrected; the instructor sees the same warning while typing.
- The student sees the parts, the total and the letter, with the rule that made an F, and a card with the whole scale. The roster file has every part.

## Security

- Passwords are stored only as bcrypt hashes.
- A session is a random token in an `HttpOnly`, `SameSite=Lax` cookie. The database keeps only its hash, and a session ends after 12 hours or at logout. One account has one session: see [One login per account](#one-login-per-account).
- All SQL uses parameters, so text from a user can never become SQL.
- Pages use `UI.esc` for all text, and the Content-Security-Policy header blocks inline scripts.
- The server refuses changes that come from pages on other sites.
- Errors show the user a short message. Details go only to the server log.
- In a CSV file, text that starts with `=`, `+`, `-` or `@` gets an apostrophe in front, so Excel shows it and does not run it as a formula. The files are sent with `Cache-Control: no-store`.
- An import checks every password like the admin form and keeps only its bcrypt hash; the answer never repeats a password.
- `-demo=false` (or `UMS_DEMO=0`) removes the demo account list and the reset button.

## Putting it on a server

```
UMS_HOST=<ssh host> deploy/demo.sh update
UMS_HOST=<ssh host> deploy/demo.sh start
```

`update` builds the Linux binary here and the image on the server, and `start` runs it. `stop` removes the containers and all demo data, and `status` shows what is running. Everything stays inside `~/ums-project` and the `ums-project` Compose project. The port and a random database password are in `.env` on the server, and they never leave it.

The app and the database have an internal network with no route out. There are no volumes and no host paths, the database lives in memory, and every container is read-only, non-root and limited in CPU and memory. `restart: "no"` means nothing starts by itself after a reboot.

Only `catalog.json` and `news.txt` from `data/wsp/` go to the server. **`students/` and `password.txt` stay on your computer:** `WSP_FILES` in `demo.sh` names the allowed files one by one. The catalog and the news still have real names of teachers, so everybody who can open the demo can see them.

## What is not done yet

- **No live connection to WSP.** Data comes from the folder and from pasted text, so it is as fresh as the last copy.
- **WSP journal.** Attendance and running grades of real students are not loaded yet, so My grades is empty for them.
- **Credits.** The WSP catalog does not show them. Imported courses get 3 credits, unless the student's transcript gives the real number.
- **One weekly slot.** A course keeps one slot in the rules and in the timetable. The other lessons are only listed in the course details.
- **Seats.** A course has the seats of its main lesson, and only students of this portal are counted in them. The numbers from WSP are shown in the list of lessons.
- **Pages do not update by themselves.** A student sees a new check-in or notification after opening or reloading a page. Only the instructor's check-in panel refreshes itself while the window is open.

## Tools

Go, PostgreSQL, Docker; Claude (AI assistant) for code and translations.
