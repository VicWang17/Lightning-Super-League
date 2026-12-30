import { Affairs, FixtureStrip, Formation, Scoreboard, Table } from '../../components/ClubPanels'
import { ClubScreen, nextMatch } from '../../hooks/useBriefing'

export default function Dashboard() {
  return <ClubScreen>{data => {
    const fixture = nextMatch(data)
    return <div className="ls-home">
      <h1 className="sr-only">{data.club.name}主看台</h1>
      <div className="ls-panel ls-matchday">
        <Scoreboard data={data} fixture={fixture}/>
        <FixtureStrip data={data} fixture={fixture}/>
      </div>
      <Formation data={data}/>
      <Table data={data}/>
      <Affairs data={data}/>
    </div>
  }}</ClubScreen>
}
