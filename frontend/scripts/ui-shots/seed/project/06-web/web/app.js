// Fills the table with the hours of this week.
const HOUR = 3_600_000_000_000; // the API counts in nanoseconds

async function showWeek() {
  const rows = await (await fetch('/api/week')).json();
  const table = document.querySelector('#week');
  table.replaceChildren(...rows.map(({ Project, Total }) => {
    const row = document.createElement('tr');
    for (const text of [Project, `${(Total / HOUR).toFixed(2)} h`]) {
      row.insertCell().textContent = text;
    }
    return row;
  }));
}

showWeek();
