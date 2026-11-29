import React from 'react';
import { PlayerRankingItemDTO, RankingSort } from '../../api/players';
import { ScoreBar } from '../ScoreBar/ScoreBar';
import { translatePosition } from '../../utils/translations';
import { formatCredits } from '../../utils/format';
import './PlayerTable.css';

interface PlayerTableProps {
  players: PlayerRankingItemDTO[];
  sort: RankingSort;
  onSortChange: (sort: RankingSort) => void;
  onSelectPlayer: (id: number) => void;
}

export const PlayerTable: React.FC<PlayerTableProps> = ({
  players,
  sort,
  onSortChange,
  onSelectPlayer,
}) => {
  const toggleScoreSort = () => {
    onSortChange(sort === 'score_desc' ? 'score_asc' : 'score_desc');
  };

  const scoreIndicator = sort === 'score_desc' ? ' ↓' : sort === 'score_asc' ? ' ↑' : '';

  return (
    <div className="player-table-container ledger-wrap">
      <table className="player-table ledger">
        <thead>
          <tr className="player-table__row">
            <th className="player-table__cell">
              <button
                type="button"
                className="player-table__sort"
                onClick={() => onSortChange('name')}
              >
                Nombre del jugador{sort === 'name' ? ' ↑' : ''}
              </button>
            </th>
            <th className="player-table__cell">Club</th>
            <th className="player-table__cell">Liga</th>
            <th className="player-table__cell">Posición</th>
            <th className="player-table__cell player-table__cell--score">
              <button type="button" className="player-table__sort" onClick={toggleScoreSort}>
                Score{scoreIndicator}
              </button>
            </th>
            <th className="player-table__cell">Créditos</th>
          </tr>
        </thead>
        <tbody>
          {players.map((player) => (
            <tr
              key={player.id}
              className="player-table__row player-table__row--interactive"
              onClick={() => onSelectPlayer(player.id)}
              tabIndex={0}
              role="button"
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  onSelectPlayer(player.id);
                }
              }}
              aria-label={`Ver perfil de ${player.name}`}
            >
              <td className="player-table__cell player-table__cell--name" data-label="Nombre del jugador">
                {player.name}
              </td>
              <td className="player-table__cell" data-label="Club">
                {player.club}
              </td>
              <td className="player-table__cell" data-label="Liga">
                {player.league}
              </td>
              <td className="player-table__cell" data-label="Posición">
                <span
                  className={`player-table__position player-table__position--${player.position.toLowerCase()}`}
                >
                  {translatePosition(player.position)}
                </span>
              </td>
              <td className="player-table__cell player-table__cell--score" data-label="Score">
                <ScoreBar score={player.score} />
              </td>
              <td
                className="player-table__cell player-table__cell--credits"
                data-label="Créditos"
              >
                {player.price === null ? (
                  '—'
                ) : (
                  <span className="player-table__credits">{`${formatCredits(player.price)} Créditos`}</span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};
