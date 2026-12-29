const { hours } = await (await fetch('hours.json')).json();
document.getElementById('total').textContent = `${hours} hours in all.`;
