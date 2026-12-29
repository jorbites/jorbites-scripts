# `contest-forms` Command

Generates prefilled Google Form voting links for participants of a Jorbites contest from a public Jorbites list.

## Usage
```bash
./jorbites-scripts contest-forms [listID-or-URL] [flags]
# OR
./jorbites-scripts contest-forms --list [listID-or-URL] [flags]
```

Aliases: `create-contest-forms`, `generate-contest-forms`

## Arguments & Flags
* `listID-or-URL`: Public Jorbites list ID (MongoDB ObjectID) or full list URL (e.g. `https://jorbites.com/lists/<listID>`).
* `--list`: Flag alternative to the positional `listID-or-URL` argument.
* `--voter`: Optional voter user ID or profile URL (`https://jorbites.com/profile/<userID>`). When set, outputs only the voting links for that voter (excluding their own recipes, or covering all recipes if they are an external judge).
* `--form-url`: Override the Google Form base URL (defaults to the official Jorbites contest voting form).

## Features & Logic
1. **Public List Verification**: Queries the `List` collection in MongoDB and verifies that `isPrivate` is `false`. Private lists are rejected.
2. **Per-Participant Voting Links**: Collects every unique recipe author in the list as a participant and generates one prefilled Google Form link per other participant's recipe (excluding each participant's own recipes).
3. **Prefilled Form Parameters**:
   - `entry.342170842`: Recipe URL (`<JORBITES_URL>/recipes/<recipeId>`)
   - `entry.767643834`: Recipe author's user ID
   - `entry.245926083`: Voter's profile URL (`<JORBITES_URL>/profile/<voterUserId>`)
4. **Grouped Output**: Prints each participant's username followed by bulleted `- <Recipe Title>: <Form Link>` entries (falling back to the user ID / recipe ID if a name or title is missing).

## Examples
### Generate links from a public list URL
```bash
$ ./jorbites-scripts contest-forms https://jorbites.com/lists/669b7be8f163ac944bc8a16e
Alice:
- Fries with love: https://docs.google.com/forms/d/e/1FAIpQLScze8Mi_GjtY6vEMNdtIDEMGKH4SqS0rRmB3UKzwPXKvRjhZQ/viewform?usp=pp_url&entry.342170842=...
- Crispy Patatas Bravas: https://docs.google.com/forms/d/e/1FAIpQLScze8Mi_GjtY6vEMNdtIDEMGKH4SqS0rRmB3UKzwPXKvRjhZQ/viewform?usp=pp_url&entry.342170842=...
Bob:
- Truffle Fries: https://docs.google.com/forms/d/e/1FAIpQLScze8Mi_GjtY6vEMNdtIDEMGKH4SqS0rRmB3UKzwPXKvRjhZQ/viewform?usp=pp_url&entry.342170842=...
```

### Generate links for a single participant (or external judge)
```bash
./jorbites-scripts contest-forms 669b7be8f163ac944bc8a16e --voter 669b7be8f163ac944bc8a16f
```

### Save links to a file
```bash
./jorbites-scripts contest-forms 669b7be8f163ac944bc8a16e > contest_links.txt
```
